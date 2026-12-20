package cache

import (
	"container/list"
	"sync"
	"time"

	"github.com/jimitchavdadev/llm-gateway/internal/types"
)

type HitKind string

const (
	Miss        HitKind = "MISS"
	HitExact    HitKind = "HIT-EXACT"
	HitSemantic HitKind = "HIT-SEMANTIC"
)

type Entry struct {
	ExactKey  string
	Embedding []float64
	Response  types.ChatResponse
	ExpiresAt time.Time
}

type LookupResult struct {
	Kind       HitKind
	Similarity float64
	Response   types.ChatResponse
}

type SemanticCache struct {
	mu        sync.Mutex
	threshold float64
	ttl       time.Duration
	maxItems  int
	exact     map[string]*list.Element
	lru       *list.List
}

func NewSemanticCache(threshold float64, ttl time.Duration, maxItems int) *SemanticCache {
	if maxItems <= 0 {
		maxItems = 512
	}
	if threshold <= 0 || threshold > 1 {
		threshold = 0.88
	}
	return &SemanticCache{
		threshold: threshold,
		ttl:       ttl,
		maxItems:  maxItems,
		exact:     make(map[string]*list.Element),
		lru:       list.New(),
	}
}

func (c *SemanticCache) Lookup(promptText string) LookupResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	key := NormalizeText(promptText)
	if el, ok := c.exact[key]; ok {
		ent := el.Value.(*Entry)
		if now.Before(ent.ExpiresAt) {
			c.lru.MoveToFront(el)
			return LookupResult{Kind: HitExact, Similarity: 1.0, Response: ent.Response}
		}
		c.removeElement(el)
	}

	qVec := LocalEmbed(promptText)
	bestSim := -1.0
	var bestEl *list.Element
	var expired []*list.Element

	for el := c.lru.Front(); el != nil; el = el.Next() {
		ent := el.Value.(*Entry)
		if !now.Before(ent.ExpiresAt) {
			expired = append(expired, el)
			continue
		}
		sim := CosineSimilarity(qVec, ent.Embedding)
		if sim >= c.threshold && sim > bestSim {
			bestSim = sim
			bestEl = el
		}
	}
	for _, el := range expired {
		c.removeElement(el)
	}

	if bestEl != nil {
		c.lru.MoveToFront(bestEl)
		return LookupResult{
			Kind:       HitSemantic,
			Similarity: bestSim,
			Response:   bestEl.Value.(*Entry).Response,
		}
	}
	return LookupResult{Kind: Miss}
}

func (c *SemanticCache) Store(promptText string, resp types.ChatResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()

	key := NormalizeText(promptText)
	if key == "" {
		return
	}
	now := time.Now()
	if el, ok := c.exact[key]; ok {
		ent := el.Value.(*Entry)
		ent.Response = resp
		ent.ExpiresAt = now.Add(c.ttl)
		c.lru.MoveToFront(el)
		return
	}

	if c.lru.Len() >= c.maxItems {
		if back := c.lru.Back(); back != nil {
			c.removeElement(back)
		}
	}

	ent := &Entry{
		ExactKey:  key,
		Embedding: LocalEmbed(promptText),
		Response:  resp,
		ExpiresAt: now.Add(c.ttl),
	}
	el := c.lru.PushFront(ent)
	c.exact[key] = el
}

func (c *SemanticCache) removeElement(el *list.Element) {
	ent := el.Value.(*Entry)
	delete(c.exact, ent.ExactKey)
	c.lru.Remove(el)
}
