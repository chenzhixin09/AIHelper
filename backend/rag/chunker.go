package rag

import "strings"

type Chunker struct {
	chunkSize    int
	chunkOverlap int
}

func NewChunker(chunkSize int, chunkOverlap int) *Chunker {
	if chunkSize <= 0 {
		chunkSize = 500
	}
	if chunkOverlap < 0 {
		chunkOverlap = 0
	}
	if chunkOverlap >= chunkSize {
		chunkOverlap = chunkSize / 4
	}
	return &Chunker{chunkSize: chunkSize, chunkOverlap: chunkOverlap}
}

func (c *Chunker) Split(text string) []string {
	if text == "" {
		return nil
	}
	rs := []rune(text)
	if len(rs) <= c.chunkSize {
		return []string{text}
	}

	step := c.chunkSize - c.chunkOverlap
	out := make([]string, 0, len(rs)/step+1)
	start := 0
	for start < len(rs) {
		end := c.pickSemanticEnd(rs, start)
		part := strings.TrimSpace(string(rs[start:end]))
		if part != "" {
			out = append(out, part)
		}
		if end >= len(rs) {
			break
		}
		nextStart := end - c.chunkOverlap
		if nextStart <= start {
			nextStart = start + step
		}
		start = nextStart
	}
	return out
}

// pickSemanticEnd 在接近 chunkSize 时优先按段落/句子边界截断，减少语义断层。
func (c *Chunker) pickSemanticEnd(rs []rune, start int) int {
	if start+c.chunkSize >= len(rs) {
		return len(rs)
	}
	idealEnd := start + c.chunkSize

	// 在尾部窗口内向前找最接近的语义边界。
	windowStart := idealEnd - minInt(120, c.chunkSize/3)
	if windowStart < start+1 {
		windowStart = start + 1
	}
	for i := idealEnd; i >= windowStart; i-- {
		if isSemanticBoundary(rs[i-1], rs, i) {
			return i
		}
	}
	return idealEnd
}

func isSemanticBoundary(prev rune, rs []rune, idx int) bool {
	switch prev {
	case '\n':
		// 连续换行优先认为是段落边界
		if idx < len(rs) && rs[idx] == '\n' {
			return true
		}
		return true
	case '。', '！', '？', '.', '!', '?', ';', '；':
		return true
	case '，', ',', '、', ':', '：':
		return true
	default:
		return false
	}
}

func minInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}
