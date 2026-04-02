package storage

import (
	"context"
	"fmt"

	"github.com/go-redis/redis/v8"
)

// SeqGenerator 按会话在 Redis 中生成单调递增的消息序号（同一实例、多实例共享同一 Redis 时全局单调）。
type SeqGenerator struct {
	rdb *redis.Client
}

func NewSeqGenerator(rdb *redis.Client) *SeqGenerator {
	if rdb == nil {
		return nil
	}
	return &SeqGenerator{rdb: rdb}
}

const seqKeyPrefix = "aihelper:session:"

func sessionMsgSeqKey(sessionID string) string {
	return seqKeyPrefix + sessionID + ":msg_seq"
}

// NextPair 在同一 Redis 事务中连续两次 INCR，保证一轮问答中用户句序号小于助手句序号，且会话内整体单调。
func (g *SeqGenerator) NextPair(ctx context.Context, sessionID string) (userSeq, assistSeq int64, err error) {
	if g == nil || g.rdb == nil {
		return 0, 0, fmt.Errorf("seq generator: redis not configured")
	}
	if sessionID == "" {
		return 0, 0, fmt.Errorf("seq generator: sessionID empty")
	}
	key := sessionMsgSeqKey(sessionID)
	pipe := g.rdb.TxPipeline()
	inc1 := pipe.Incr(ctx, key)
	inc2 := pipe.Incr(ctx, key)
	if _, err = pipe.Exec(ctx); err != nil {
		return 0, 0, err
	}
	return inc1.Val(), inc2.Val(), nil
}
