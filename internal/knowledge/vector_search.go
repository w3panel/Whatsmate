package knowledge

import (
	"context"
	"fmt"

	"github.com/shridarpatil/whatomate/internal/models"
	"gorm.io/gorm"
)

// vectorSearch queries pgvector cosine similarity across knowledge_chunks whose
// embedding_dim matches dim, strictly scoped to organization_id and active docs/KBs.
func vectorSearch(ctx context.Context, db *gorm.DB, f searchFilter, queryVec []float32, dim int) ([]SearchCandidate, error) {
	if len(f.KBIDs) == 0 || len(queryVec) == 0 || dim <= 0 || len(queryVec) != dim {
		return nil, nil
	}

	kbStatuses := []string{models.KBStatusActive}
	if f.AllowPaused {
		kbStatuses = append(kbStatuses, models.KBStatusPaused)
	}

	vecLit := FormatVectorLiteral(queryVec)
	vecType := fmt.Sprintf("vector(%d)", dim)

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
			GREATEST(0, 1 - (kc.embedding::` + vecType + ` <=> ?::` + vecType + `)) AS vector_score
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
		WHERE kc.organization_id = ?
		  AND kc.knowledge_base_id IN ?
		  AND kc.deleted_at IS NULL
		  AND kc.embedding IS NOT NULL
		  AND kc.embedding_dim = ?
	`
	args := []any{vecLit, kbStatuses, f.OrgID, f.KBIDs, dim}

	if len(f.SourceTypes) > 0 {
		sql += ` AND ks.source_type IN ?`
		args = append(args, f.SourceTypes)
	}

	sql += ` ORDER BY kc.embedding::` + vecType + ` <=> ?::` + vecType + ` ASC LIMIT ?`
	args = append(args, vecLit, f.Limit)

	return scanSearchCandidates(ctx, db, sql, args...)
}
