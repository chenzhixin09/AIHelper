package rag

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/go-redis/redis/v8"
)

const embedBatchSize = 32

type RAGIndexer struct {
	embedder Embedder
	chunker  *Chunker
	redis    *redis.Client
}

// 构造RAG索引器
func NewRAGIndexer(embedder Embedder, chunker *Chunker, redisClient *redis.Client) *RAGIndexer {
	return &RAGIndexer{
		embedder: embedder,
		chunker:  chunker,
		redis:    redisClient,
	}
}

// 实现建库，分词，向量化，存储到redis
func (r *RAGIndexer) Index(ctx context.Context, doc DocMeta, content string) (int, error) {
	if r.redis == nil || r.embedder == nil || r.chunker == nil {
		return 0, fmt.Errorf("rag indexer not configured")
	}
	parts := r.chunker.Split(content)
	if len(parts) == 0 {
		return 0, nil
	}

	allVecs := make([][]float64, len(parts))
	for start := 0; start < len(parts); start += embedBatchSize {
		end := start + embedBatchSize
		if end > len(parts) {
			end = len(parts)
		}
		batch := parts[start:end]
		vecs, err := r.embedder.EmbedStrings(ctx, batch)
		if err != nil {
			return 0, err
		}
		if len(vecs) != len(batch) {
			return 0, fmt.Errorf("embedder returned %d vectors for %d texts", len(vecs), len(batch))
		}
		for j := range vecs {
			allVecs[start+j] = vecs[j]
		}
	}

	pipe := r.redis.Pipeline()
	for i, part := range parts {
		vec := allVecs[i]
		chunkID := fmt.Sprintf("%s:%d", doc.DocID, i)
		vecRaw, _ := json.Marshal(vec)
		key := chunkKey(doc.UserID, chunkID)

		pipe.HSet(ctx, key, map[string]any{
			"doc_id":  doc.DocID,
			"user_id": doc.UserID,
			"idx":     i,
			"text":    part,
			"vector":  string(vecRaw),
		})
		pipe.SAdd(ctx, allChunksKey(doc.UserID), chunkID)
		pipe.SAdd(ctx, docChunksKey(doc.UserID, doc.DocID), chunkID)
	}
	_, err := pipe.Exec(ctx)
	if err != nil {
		return 0, err
	}
	return len(parts), nil
}
