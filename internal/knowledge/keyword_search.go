package knowledge

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/models"
	"gorm.io/gorm"
)

// SearchCandidate represents a single matched chunk before/after ranking.
type SearchCandidate struct {
	ChunkID         uuid.UUID      `json:"chunk_id"`
	KnowledgeBaseID uuid.UUID      `json:"knowledge_base_id"`
	SourceID        uuid.UUID      `json:"source_id"`
	DocumentID      uuid.UUID      `json:"document_id"`
	SourceTitle     string         `json:"source_title"`
	SourceType      string         `json:"source_type"`
	SourceURL       string         `json:"source_url,omitempty"`
	FileName        string         `json:"file_name,omitempty"`
	Heading         string         `json:"heading,omitempty"`
	Content         string         `json:"content"`
	TokenCount      int            `json:"token_count"`
	LastIndexedAt   *time.Time     `json:"last_indexed_at,omitempty"`
	Metadata        models.JSONB   `json:"metadata,omitempty"`
	VectorScore     float64        `json:"vector_score"`
	FTSScore        float64        `json:"fts_score"`
	Score           float64        `json:"score"`
}

type searchFilter struct {
	OrgID       uuid.UUID
	KBIDs       []uuid.UUID
	SourceTypes []string
	AllowPaused bool
	Limit       int
}

// keywordSearch runs PostgreSQL Full-Text Search over knowledge_chunks.search_vector.
// It tries websearch_to_tsquery (AND semantics) first and supplements with an
// OR-token tsquery when fewer than limit hits are found so natural-language
// conversational queries still recall partial keyword matches.
func keywordSearch(ctx context.Context, db *gorm.DB, f searchFilter, query string) ([]SearchCandidate, error) {
	if len(f.KBIDs) == 0 || strings.TrimSpace(query) == "" {
		return nil, nil
	}

	andHits, err := runFTSQuery(ctx, db, f, "websearch_to_tsquery('english', ?)", query, f.Limit)
	if err != nil {
		return nil, err
	}
	if len(andHits) >= f.Limit {
		return andHits, nil
	}

	orExpr := buildORTSQueryExpr(query)
	if orExpr == "" {
		return andHits, nil
	}

	orHits, err := runFTSQuery(ctx, db, f, "to_tsquery('english', ?)", orExpr, f.Limit)
	if err != nil {
		return andHits, nil
	}

	seen := make(map[uuid.UUID]struct{}, len(andHits))
	merged := make([]SearchCandidate, 0, f.Limit)
	for _, h := range andHits {
		seen[h.ChunkID] = struct{}{}
		merged = append(merged, h)
	}
	for _, h := range orHits {
		if _, ok := seen[h.ChunkID]; ok {
			continue
		}
		seen[h.ChunkID] = struct{}{}
		// Slightly discount relaxed OR hits relative to strict AND matches.
		h.FTSScore *= 0.8
		merged = append(merged, h)
		if len(merged) >= f.Limit {
			break
		}
	}
	return merged, nil
}

func runFTSQuery(ctx context.Context, db *gorm.DB, f searchFilter, tsQueryExpr, queryArg string, limit int) ([]SearchCandidate, error) {
	kbStatuses := []string{models.KBStatusActive}
	if f.AllowPaused {
		kbStatuses = append(kbStatuses, models.KBStatusPaused)
	}

	sql := `
		SELECT
			kc.id AS chunk_id,
			kc.knowledge_base_id,
			kc.source_id,
			kc.document_id,
			ks.title AS source_title,
			ks.source_type,
			ks.source_url,
			ks.file_name,
			kc.heading,
			kc.content,
			kc.token_count,
			ks.last_indexed_at,
			kc.metadata,
			ts_rank_cd(kc.search_vector, q) AS fts_score
		FROM knowledge_chunks kc
		JOIN knowledge_documents kd
		  ON kd.id = kc.document_id
		 AND kd.organization_id = kc.organization_id
		 AND kd.is_active = true
		 AND kd.deleted_at IS NULL
		JOIN knowledge_sources ks
		  ON ks.id = kc.source_id
		 AND ks.organization_id = kc.organization_id
		 AND ks.status = 'indexed'
		 AND ks.deleted_at IS NULL
		JOIN knowledge_bases kb
		  ON kb.id = kc.knowledge_base_id
		 AND kb.organization_id = kc.organization_id
		 AND kb.status IN ?
		 AND kb.deleted_at IS NULL
		CROSS JOIN ` + tsQueryExpr + ` AS q
		WHERE kc.organization_id = ?
		  AND kc.knowledge_base_id IN ?
		  AND kc.deleted_at IS NULL
		  AND kc.search_vector @@ q
	`
	args := []any{kbStatuses, queryArg, f.OrgID, f.KBIDs}

	if len(f.SourceTypes) > 0 {
		sql += ` AND ks.source_type IN ?`
		args = append(args, f.SourceTypes)
	}

	sql += ` ORDER BY fts_score DESC, kc.chunk_index ASC LIMIT ?`
	args = append(args, limit)

	return scanSearchCandidates(ctx, db, sql, args...)
}

type rawSearchRow struct {
	ChunkID         uuid.UUID  `gorm:"column:chunk_id"`
	KnowledgeBaseID uuid.UUID  `gorm:"column:knowledge_base_id"`
	SourceID        uuid.UUID  `gorm:"column:source_id"`
	DocumentID      uuid.UUID  `gorm:"column:document_id"`
	SourceTitle     string     `gorm:"column:source_title"`
	SourceType      string     `gorm:"column:source_type"`
	SourceURL       string     `gorm:"column:source_url"`
	FileName        string     `gorm:"column:file_name"`
	Heading         string     `gorm:"column:heading"`
	Content         string     `gorm:"column:content"`
	TokenCount      int        `gorm:"column:token_count"`
	LastIndexedAt   *time.Time `gorm:"column:last_indexed_at"`
	MetadataRaw     []byte     `gorm:"column:metadata"`
	VectorScore     float64    `gorm:"column:vector_score"`
	FTSScore        float64    `gorm:"column:fts_score"`
}

func scanSearchCandidates(ctx context.Context, db *gorm.DB, sql string, args ...any) ([]SearchCandidate, error) {
	var rawRows []rawSearchRow
	if err := db.WithContext(ctx).Raw(sql, args...).Scan(&rawRows).Error; err != nil {
		return nil, err
	}
	out := make([]SearchCandidate, len(rawRows))
	for i, r := range rawRows {
		var meta models.JSONB
		if len(r.MetadataRaw) > 0 {
			_ = json.Unmarshal(r.MetadataRaw, &meta)
		}
		out[i] = SearchCandidate{
			ChunkID:         r.ChunkID,
			KnowledgeBaseID: r.KnowledgeBaseID,
			SourceID:        r.SourceID,
			DocumentID:      r.DocumentID,
			SourceTitle:     r.SourceTitle,
			SourceType:      r.SourceType,
			SourceURL:       r.SourceURL,
			FileName:        r.FileName,
			Heading:         r.Heading,
			Content:         r.Content,
			TokenCount:      r.TokenCount,
			LastIndexedAt:   r.LastIndexedAt,
			Metadata:        meta,
			VectorScore:     r.VectorScore,
			FTSScore:        r.FTSScore,
		}
	}
	return out, nil
}

func buildORTSQueryExpr(raw string) string {
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			tok := cur.String()
			if len(tok) >= 2 {
				tokens = append(tokens, tok)
			}
			cur.Reset()
		}
	}
	for _, r := range strings.ToLower(raw) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	if len(tokens) == 0 {
		return ""
	}
	if len(tokens) > 12 {
		tokens = tokens[:12]
	}
	return strings.Join(tokens, " | ")
}
