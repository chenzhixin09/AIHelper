package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/go-redis/redis/v8"
)

type Retriever struct {
	redis *redis.Client
}

func NewRetriever(redisClient *redis.Client) *Retriever {
	return &Retriever{redis: redisClient}
}

// 用户问题向量和数据库向量对比查找
func (r *Retriever) Retrieve(ctx context.Context, userID string, queryVec []float64, topK int) ([]RetrieveResult, error) {
	if r.redis == nil || userID == "" || topK <= 0 {
		return nil, nil
	}
	chunkIDs, err := r.redis.SMembers(ctx, allChunksKey(userID)).Result()
	if err != nil {
		return nil, err
	}
	if len(chunkIDs) == 0 {
		return nil, nil
	}

	results := make([]RetrieveResult, 0, len(chunkIDs))
	for _, chunkID := range chunkIDs {
		fields, hErr := r.redis.HGetAll(ctx, chunkKey(userID, chunkID)).Result()
		if hErr != nil || len(fields) == 0 {
			continue
		}
		var vec []float64
		if unmarshalErr := json.Unmarshal([]byte(fields["vector"]), &vec); unmarshalErr != nil {
			continue
		}
		score := cosine(queryVec, vec)
		idx, _ := strconv.Atoi(fields["idx"])
		_ = idx
		results = append(results, RetrieveResult{
			DocID:   fields["doc_id"],
			ChunkID: chunkID,
			Text:    fields["text"],
			Score:   score,
		})
	}

	sort.Slice(results, func(i, j int) bool { return results[i].Score > results[j].Score })
	if len(results) > topK {
		results = results[:topK]
	}
	return results, nil
}

func (r *Retriever) DeleteDocChunks(ctx context.Context, userID string, docID string) error {
	if r.redis == nil || userID == "" || docID == "" {
		return nil
	}
	docKey := docChunksKey(userID, docID)
	chunkIDs, err := r.redis.SMembers(ctx, docKey).Result()
	if err != nil {
		return err
	}
	pipe := r.redis.Pipeline()
	for _, chunkID := range chunkIDs {
		pipe.Del(ctx, chunkKey(userID, chunkID))
		pipe.SRem(ctx, allChunksKey(userID), chunkID)
	}
	pipe.Del(ctx, docKey)
	_, err = pipe.Exec(ctx)
	return err
}

func cosine(a []float64, b []float64) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	if n == 0 {
		return 0
	}
	var dot, aa, bb float64
	for i := 0; i < n; i++ {
		dot += a[i] * b[i]
		aa += a[i] * a[i]
		bb += b[i] * b[i]
	}
	if aa == 0 || bb == 0 {
		return 0
	}
	return dot / (math.Sqrt(aa) * math.Sqrt(bb))
}

func namespacePrefix(userID string) string {
	return fmt.Sprintf("kb:%s", userID)
}

func allChunksKey(userID string) string {
	return fmt.Sprintf("%s:chunks", namespacePrefix(userID))
}

func docChunksKey(userID string, docID string) string {
	return fmt.Sprintf("%s:doc:%s:chunks", namespacePrefix(userID), docID)
}

func chunkKey(userID string, chunkID string) string {
	return fmt.Sprintf("%s:chunk:%s", namespacePrefix(userID), chunkID)
}
