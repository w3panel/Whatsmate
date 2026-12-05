package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/zerodha/logf"
)

const (
	// KnowledgeStreamName is the dedicated Redis stream for Knowledge Base jobs.
	// Kept strictly separate from the campaign recipient stream.
	KnowledgeStreamName = "whatomate:knowledge"

	// KnowledgeConsumerGroup is the consumer group for Knowledge Base workers.
	KnowledgeConsumerGroup = "knowledge-workers"

	// JobTypeKnowledgeIngest triggers extraction, chunking, embedding, and indexing.
	JobTypeKnowledgeIngest JobType = "knowledge_ingest"
)

// KnowledgeIngestJob is the stream payload for a Knowledge Base ingestion/reindex job.
type KnowledgeIngestJob struct {
	JobID           uuid.UUID `json:"job_id"`
	OrganizationID  uuid.UUID `json:"organization_id"`
	KnowledgeBaseID uuid.UUID `json:"knowledge_base_id"`
	SourceID        uuid.UUID `json:"source_id"`
	JobType         string    `json:"job_type"`
	TargetVersion   int       `json:"target_version"`
	EnqueuedAt      time.Time `json:"enqueued_at"`
}

// KnowledgeQueue enqueues Knowledge Base background jobs.
type KnowledgeQueue interface {
	EnqueueKnowledgeIngest(ctx context.Context, job *KnowledgeIngestJob) error
	Close() error
}

// KnowledgeJobHandler processes Knowledge Base ingestion jobs.
type KnowledgeJobHandler interface {
	HandleKnowledgeIngestJob(ctx context.Context, job *KnowledgeIngestJob) error
}

// KnowledgeRedisQueue implements KnowledgeQueue using a dedicated Redis stream.
type KnowledgeRedisQueue struct {
	client *redis.Client
	log    logf.Logger
}

// NewKnowledgeRedisQueue creates a new Redis queue for Knowledge Base jobs.
func NewKnowledgeRedisQueue(client *redis.Client, log logf.Logger) *KnowledgeRedisQueue {
	return &KnowledgeRedisQueue{client: client, log: log}
}

// EnqueueKnowledgeIngest adds a Knowledge Base ingestion job to whatomate:knowledge.
func (q *KnowledgeRedisQueue) EnqueueKnowledgeIngest(ctx context.Context, job *KnowledgeIngestJob) error {
	if job.EnqueuedAt.IsZero() {
		job.EnqueuedAt = time.Now()
	}

	payload, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("marshal knowledge ingest job: %w", err)
	}

	if _, err := q.client.XAdd(ctx, &redis.XAddArgs{
		Stream: KnowledgeStreamName,
		Values: map[string]any{
			"type":    string(JobTypeKnowledgeIngest),
			"payload": string(payload),
		},
	}).Result(); err != nil {
		return fmt.Errorf("enqueue knowledge ingest job: %w", err)
	}
	return nil
}

// Close is a no-op because the Redis client is managed externally.
func (q *KnowledgeRedisQueue) Close() error { return nil }

// KnowledgeRedisConsumer consumes Knowledge Base jobs from whatomate:knowledge.
type KnowledgeRedisConsumer struct {
	client     *redis.Client
	log        logf.Logger
	consumerID string
}

// NewKnowledgeRedisConsumer initializes the knowledge-workers consumer group.
func NewKnowledgeRedisConsumer(client *redis.Client, log logf.Logger) (*KnowledgeRedisConsumer, error) {
	hostname, _ := os.Hostname()
	consumerID := fmt.Sprintf("kb-worker-%s-%d", hostname, os.Getpid())

	c := &KnowledgeRedisConsumer{
		client:     client,
		log:        log,
		consumerID: consumerID,
	}

	err := client.XGroupCreateMkStream(context.Background(), KnowledgeStreamName, KnowledgeConsumerGroup, "0").Err()
	if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
		return nil, fmt.Errorf("create knowledge consumer group: %w", err)
	}

	log.Info("Knowledge Redis consumer initialized", "consumer_id", consumerID)
	return c, nil
}

// Consume reads and processes Knowledge Base jobs until ctx is cancelled.
func (c *KnowledgeRedisConsumer) Consume(ctx context.Context, handler KnowledgeJobHandler) error {
	c.log.Info("Starting to consume knowledge jobs", "consumer_id", c.consumerID)

	if err := c.claimPendingMessages(ctx, handler); err != nil {
		c.log.Warn("Failed to claim pending knowledge messages", "error", err)
	}

	for {
		select {
		case <-ctx.Done():
			c.log.Info("Knowledge consumer shutting down")
			return ctx.Err()
		default:
		}

		streams, err := c.client.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    KnowledgeConsumerGroup,
			Consumer: c.consumerID,
			Streams:  []string{KnowledgeStreamName, ">"},
			Count:    1,
			Block:    BlockTimeout,
		}).Result()
		if err != nil {
			if err == redis.Nil {
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			c.log.Error("Failed to read from knowledge stream", "error", err)
			time.Sleep(time.Second)
			continue
		}

		for _, stream := range streams {
			for _, msg := range stream.Messages {
				if err := c.processMessage(ctx, msg, handler); err != nil {
					c.log.Error("Failed to process knowledge message", "error", err, "message_id", msg.ID)
					continue
				}
				if err := c.client.XAck(ctx, KnowledgeStreamName, KnowledgeConsumerGroup, msg.ID).Err(); err != nil {
					c.log.Error("Failed to ACK knowledge message", "error", err, "message_id", msg.ID)
				}
			}
		}
	}
}

func (c *KnowledgeRedisConsumer) claimPendingMessages(ctx context.Context, handler KnowledgeJobHandler) error {
	pending, err := c.client.XPendingExt(ctx, &redis.XPendingExtArgs{
		Stream: KnowledgeStreamName,
		Group:  KnowledgeConsumerGroup,
		Start:  "-",
		End:    "+",
		Count:  100,
		Idle:   ClaimMinIdleTime,
	}).Result()
	if err != nil {
		return fmt.Errorf("get pending knowledge messages: %w", err)
	}
	if len(pending) == 0 {
		return nil
	}

	c.log.Info("Claiming stale pending knowledge messages", "count", len(pending))
	for _, p := range pending {
		messages, err := c.client.XClaim(ctx, &redis.XClaimArgs{
			Stream:   KnowledgeStreamName,
			Group:    KnowledgeConsumerGroup,
			Consumer: c.consumerID,
			MinIdle:  ClaimMinIdleTime,
			Messages: []string{p.ID},
		}).Result()
		if err != nil {
			c.log.Error("Failed to claim knowledge message", "error", err, "message_id", p.ID)
			continue
		}
		for _, msg := range messages {
			if err := c.processMessage(ctx, msg, handler); err != nil {
				c.log.Error("Failed to process claimed knowledge message", "error", err, "message_id", msg.ID)
				continue
			}
			if err := c.client.XAck(ctx, KnowledgeStreamName, KnowledgeConsumerGroup, msg.ID).Err(); err != nil {
				c.log.Error("Failed to ACK claimed knowledge message", "error", err, "message_id", msg.ID)
			}
		}
	}
	return nil
}

func (c *KnowledgeRedisConsumer) processMessage(ctx context.Context, msg redis.XMessage, handler KnowledgeJobHandler) error {
	jobType, ok := msg.Values["type"].(string)
	if !ok {
		return fmt.Errorf("invalid knowledge message: missing type")
	}
	payload, ok := msg.Values["payload"].(string)
	if !ok {
		return fmt.Errorf("invalid knowledge message: missing payload")
	}

	switch JobType(jobType) {
	case JobTypeKnowledgeIngest:
		var job KnowledgeIngestJob
		if err := json.Unmarshal([]byte(payload), &job); err != nil {
			return fmt.Errorf("unmarshal knowledge ingest job: %w", err)
		}
		return handler.HandleKnowledgeIngestJob(ctx, &job)
	default:
		return fmt.Errorf("unknown knowledge job type: %s", jobType)
	}
}

// Close is a no-op because the Redis client is managed externally.
func (c *KnowledgeRedisConsumer) Close() error { return nil }
