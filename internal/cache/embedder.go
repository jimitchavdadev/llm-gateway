package cache

import (
	"hash/fnv"
	"math"
	"strings"
	"unicode"
)

const EmbedDim = 128

func NormalizeText(s string) string {
	var b strings.Builder
	prevSpace := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			prevSpace = false
		} else if !prevSpace {
			b.WriteByte(' ')
			prevSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

// LocalEmbed computes a deterministic L2-normalized dense vector over word unigrams,
// bigrams, and character trigrams so semantic caching works offline with zero dependencies.
func LocalEmbed(text string) []float64 {
	vec := make([]float64, EmbedDim)
	norm := NormalizeText(text)
	if norm == "" {
		return vec
	}

	tokens := strings.Fields(norm)
	for i, tok := range tokens {
		addFeature(vec, "w:"+tok, 2.0)
		if i+1 < len(tokens) {
			addFeature(vec, "b:"+tok+"_"+tokens[i+1], 1.5)
		}
		if len(tok) >= 3 {
			for j := 0; j <= len(tok)-3; j++ {
				addFeature(vec, "c:"+tok[j:j+3], 0.75)
			}
		}
	}

	var sq float64
	for _, v := range vec {
		sq += v * v
	}
	if sq > 0 {
		inv := 1.0 / math.Sqrt(sq)
		for i := range vec {
			vec[i] *= inv
		}
	}
	return vec
}

func addFeature(vec []float64, feat string, weight float64) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(feat))
	sum := h.Sum64()
	idx := int(sum % uint64(EmbedDim))
	sign := 1.0
	if (sum>>63)&1 == 1 {
		sign = -1.0
	}
	vec[idx] += sign * weight
}

func CosineSimilarity(a, b []float64) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot float64
	for i := range a {
		dot += a[i] * b[i]
	}
	return dot
}
