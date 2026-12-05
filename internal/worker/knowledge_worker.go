package worker

import (
	"context"
	"fmt"
	"net/http"

	"github.com/redis/go-redis/v9"
	"github.com/shridarpatil/whatomate/internal/config"
	"github.com/shridarpatil/whatomate/internal/knowledge"
	"github.com/shridarpatil/whatomate/internal/queue"
	"github.com/shridarpatil/whatomate/internal/storage"
	"github.com/zerodha/logf"
	"gorm.io/gorm"
)

// KnowledgeWorker consumes jobs from the dedicated whatomate:knowledge Redis
// stream and executes KnowledgeIngestor pipelines.
type KnowledgeWorker struct {
	Consumer *queue.KnowledgeRedisConsumer
	Ingestor *KnowledgeIngestor
	Log      logf.Logger
}

var _ queue.KnowledgeJobHandler = (*KnowledgeWorker)(nil)

// NewKnowledgeWorker creates a Knowledge Base worker bound to whatomate:knowledge.
func NewKnowledgeWorker(
	cfg *config.Config,
	db *gorm.DB,
	rdb *redis.Client,
	s3Client *storage.S3Client,
	httpClient *http.Client,
	log logf.Logger,
) (*KnowledgeWorker, error) {
	consumer, err := queue.NewKnowledgeRedisConsumer(rdb, log)
	if err != nil {
		return nil, fmt.Errorf("create knowledge consumer: %w", err)
	}
	var storageCfg *config.StorageConfig
	if cfg != nil {
		storageCfg = &cfg.Storage
	}
	return &KnowledgeWorker{
		Consumer: consumer,
		Ingestor: &KnowledgeIngestor{
			DB:         db,
			FileStore:  knowledge.NewFileStore(storageCfg, s3Client),
			HTTPClient: httpClient,
			Log:        log,
		},
		Log: log,
	}, nil
}

// Run starts consuming Knowledge Base ingestion jobs until ctx is cancelled.
func (w *KnowledgeWorker) Run(ctx context.Context) error {
	w.Log.Info("Knowledge worker starting")
	if err := w.Consumer.Consume(ctx, w); err != nil && ctx.Err() == nil {
		return fmt.Errorf("knowledge consumer error: %w", err)
	}
	w.Log.Info("Knowledge worker stopped")
	return nil
}

// HandleKnowledgeIngestJob delegates ingestion to KnowledgeIngestor.
func (w *KnowledgeWorker) HandleKnowledgeIngestJob(ctx context.Context, job *queue.KnowledgeIngestJob) error {
	return w.Ingestor.Ingest(ctx, job)
}

// Close releases consumer resources.
func (w *KnowledgeWorker) Close() error {
	if w.Consumer != nil {
		return w.Consumer.Close()
	}
	return nil
}
