package knowledge

import (
	"sort"

	"github.com/google/uuid"
)

const rrfK = 60.0

// rankHybridCandidates merges vector and FTS candidate lists using Reciprocal
// Rank Fusion (RRF), deduplicates by chunk ID, and returns up to topK hits.
func rankHybridCandidates(vecHits, ftsHits []SearchCandidate, topK int, minScore float64) []SearchCandidate {
	if topK <= 0 {
		topK = 5
	}

	byID := make(map[uuid.UUID]*SearchCandidate, len(vecHits)+len(ftsHits))

	for rank, hit := range vecHits {
		c := hit
		c.Score += 1.0 / (rrfK + float64(rank+1))
		byID[c.ChunkID] = &c
	}

	for rank, hit := range ftsHits {
		rrf := 1.0 / (rrfK + float64(rank+1))
		if existing, ok := byID[hit.ChunkID]; ok {
			existing.FTSScore = hit.FTSScore
			existing.Score += rrf
		} else {
			c := hit
			c.Score = rrf
			byID[c.ChunkID] = &c
		}
	}

	merged := make([]SearchCandidate, 0, len(byID))
	for _, item := range byID {
		// If minScore is requested and the chunk has no FTS hit, require vector
		// cosine similarity >= minScore so irrelevant semantic neighbors are filtered.
		if minScore > 0 && item.FTSScore == 0 && item.VectorScore < minScore {
			continue
		}
		merged = append(merged, *item)
	}

	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].Score != merged[j].Score {
			return merged[i].Score > merged[j].Score
		}
		if merged[i].VectorScore != merged[j].VectorScore {
			return merged[i].VectorScore > merged[j].VectorScore
		}
		return merged[i].FTSScore > merged[j].FTSScore
	})

	if len(merged) > topK {
		merged = merged[:topK]
	}
	return merged
}
