# MCP 功能接入说明

## 本次目标

新增一个独立运行的 MCP Server，并提供 MCP Client 连通性示例，先完成工具层接入，不实现 AI 调用链。

## 变更内容

1. 目录重构：`mcpserver` 更名为 `mcp`，`weather_tool.go` 更名为 `server.go`
   - 使用 `github.com/mark3labs/mcp-go/mcp`
   - 使用 `github.com/mark3labs/mcp-go/server`
   - 注册工具 `query_weather`
2. MCP Server 调整为后端进程内独立 HTTP 服务（`/mcp`）
   - 默认地址：`127.0.0.1:18081`
   - 协议端点：`/mcp`
3. 新增全局单例 MCP Client：`mcp.InitGlobalClient()`
   - 后端启动时自动初始化：`initialize -> notifications/initialized -> tools/list`
4. `main.go` 启动流程新增：
   - 启动 MCP Server
   - 初始化 MCP Client 单例
5. `service/session/sessionService.go` 构造函数新增 `mcpClient` 注入参数。
6. 更新 `README.md`，补充自动启动和注入说明。

## 会话服务接入（本次新增）

1. `service/session/sessionService.go` 每次请求都会追加 MCP 系统提示词，明确模型身份与工具使用规范。
2. 对话调用时通过 `WithTools` 传入可用工具列表（当前 `query_weather`）。
3. 当模型返回 tool call 时，后端会调用 MCP Client 获取工具结果，并将工具结果以 `tool` 角色消息回填到上下文后继续请求模型。
4. 当模型返回自然语言内容时，结束工具循环并返回结果；流式接口会按分片回调向前端持续输出。

## 后续计划（下一步）

1. 将 `query_weather` 从 mock 数据切换为真实天气 API。
2. 在 AI 会话服务中增加 MCP Client 调度层，将模型请求与工具调用打通。
3. 根据业务需要补充更多工具（如时区、汇率、内部知识查询等）。
