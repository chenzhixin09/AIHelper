package ai

// StreamChunk 表示流式生成中的一帧，用于区分自然语言增量与工具调用增量。
type StreamChunk struct {
	Type     string // StreamChunkTypeText | StreamChunkTypeToolCall | StreamChunkTypeDone
	Content  string // Type=text 时为文本增量
	ToolCall *ToolCall
}

const (
	StreamChunkTypeText     = "text"
	StreamChunkTypeToolCall = "tool_call"
	StreamChunkTypeDone     = "done"
)

// ToolCall 流式工具调用增量；同一逻辑工具调用可能多帧到达，需用 ToolCallID 或 Index 合并。
type ToolCall struct {
	Name       string
	Arguments  string // JSON 参数片段（流式拼接）
	ToolCallID string // 对应 provider 的 call id，可与下行 ToolMessage 对齐
	Index      *int   // 多 tool_calls 时用于与 ToolCallID 一起定位
}
