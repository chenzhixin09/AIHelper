package config

import (
	"os"
	"strings"
	"time"
)

const (
	defaultRAGEnabled             = true
	defaultRAGTopK                = 3
	defaultRAGChunkSize           = 500
	defaultRAGChunkOverlap        = 80
	defaultRAGUploadMaxMB         = 10
	defaultRAGQueryTimeoutSeconds = 8
	defaultRAGIndexQueue          = "aihelper.rag.index"
	defaultRAGEmbeddingDimensions = 128
	defaultRAGAllowedExtensions   = ".txt,.md"
	defaultRAGWorkerCount         = 3
	defaultRAGWorkerPrefetch      = 10
)

// RagModelConfig 远程向量模型（如火山方舟 Ark）连接信息。
type RagModelConfig struct {
	RagBaseUrl string
	APIKey     string
	Model      string
}

type RAGConfig struct {
	Enabled           bool
	TopK              int
	ChunkSize         int
	ChunkOverlap      int
	UploadMaxBytes    int64
	QueryTimeout      time.Duration
	IndexQueue        string
	EmbeddingDims     int
	AllowedExtensions map[string]struct{}
	WorkerCount       int
	WorkerPrefetch    int
	RagModelConfig    RagModelConfig
}

func LoadRAGConfig() RAGConfig {
	enabled := envBool("RAG_ENABLED", defaultRAGEnabled)
	topK := envIntWithMin("RAG_TOPK", defaultRAGTopK, 1)
	chunkSize := envIntWithMin("RAG_CHUNK_SIZE", defaultRAGChunkSize, 100)
	chunkOverlap := envIntWithMin("RAG_CHUNK_OVERLAP", defaultRAGChunkOverlap, 0)
	uploadMaxMB := envIntWithMin("RAG_UPLOAD_MAX_MB", defaultRAGUploadMaxMB, 1)
	queryTimeout := envDurationSeconds("RAG_QUERY_TIMEOUT_SECONDS", defaultRAGQueryTimeoutSeconds, 1)
	embeddingDims := envIntWithMin("RAG_EMBEDDING_DIMS", defaultRAGEmbeddingDimensions, 16)
	indexQueue := envString("RAG_INDEX_QUEUE", defaultRAGIndexQueue)
	workerCount := envIntWithMin("RAG_WORKER_COUNT", defaultRAGWorkerCount, 1)
	workerPrefetch := envIntWithMin("RAG_WORKER_PREFETCH", defaultRAGWorkerPrefetch, 1)

	allowed := parseAllowedExtensions(os.Getenv("RAG_ALLOWED_EXTENSIONS"))
	if len(allowed) == 0 {
		allowed = parseAllowedExtensions(defaultRAGAllowedExtensions)
	}

	ragModel := RagModelConfig{
		RagBaseUrl: strings.TrimSpace(os.Getenv("RAG_MODEL_BASE_URL")),
		APIKey:     strings.TrimSpace(os.Getenv("RAG_MODEL_API_KEY")),
		Model:      strings.TrimSpace(os.Getenv("RAG_MODEL_NAME")),
	}

	return RAGConfig{
		Enabled:           enabled,
		TopK:              topK,
		ChunkSize:         chunkSize,
		ChunkOverlap:      chunkOverlap,
		UploadMaxBytes:    int64(uploadMaxMB) * 1024 * 1024,
		QueryTimeout:      queryTimeout,
		IndexQueue:        indexQueue,
		EmbeddingDims:     embeddingDims,
		AllowedExtensions: allowed,
		WorkerCount:       workerCount,
		WorkerPrefetch:    workerPrefetch,
		RagModelConfig:    ragModel,
	}
}

func parseAllowedExtensions(raw string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, item := range strings.Split(raw, ",") {
		v := strings.ToLower(strings.TrimSpace(item))
		if v == "" {
			continue
		}
		if !strings.HasPrefix(v, ".") {
			v = "." + v
		}
		out[v] = struct{}{}
	}
	return out
}

func maxInt(v int, min int) int {
	if v < min {
		return min
	}
	return v
}
