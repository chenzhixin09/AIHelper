# AIHelper

一个用于搭建 AI 对话应用后端的 Go 项目骨架，当前主链路已接入 DashScope（OpenAI 兼容接口）并提供统一 JSON 契约。

## 项目结构

```text
AIHelper
├── main.go
├── config
│   ├── ai.go
│   └── auth.go
├── common
│   └── response.go
├── controller
│   ├── session/session.go
│   └── user/user.go
├── dao
│   ├── chat_dao.go
│   └── user_dao.go
├── model
│   ├── chat.go
│   └── user.go
├── router
│   ├── router.go
│   ├── AI.go
│   └── user.go
├── service
│   ├── session/sessionService.go
│   ├── auth/auth_service.go
│   └── chat_service.go (legacy)
├── storage
│   ├── mysql.go
│   └── redis.go
└── document
```

## 模块说明

- `router`: 路由注册与接口入口。
- `controller`: 处理 HTTP 请求参数、响应格式与错误码。
- `config`: 模型基础配置（`BaseURL`/`Model`/`Timeout`）。
- `service`: 业务逻辑层，处理核心对话逻辑。
- `dao`: 数据访问层，当前为持久化预留实现。
- `model`: 请求/响应数据结构定义。
- `common`: 公共工具与统一响应结构。
- `service/chat_service.go`: 遗留 mock 实现，当前未接入路由主链路。

## 依赖注入（DI）约定

- 所有依赖（`DB`、`Redis`、`DAO`、`Service`、`Controller`）统一在 `main.go` 中装配。
- `router` 层只负责路由绑定，不再创建业务依赖。
- `controller` 通过构造函数注入 `service`，`service` 通过构造函数注入 `dao`。
- 配置统一通过 `config.MustLoad()/LoadAll()` 在 `main.go` 读取一次，再向 `storage/service` 注入；下层禁止再调用 `LoadXxxConfig()`。

## 已提供接口

### 1) 健康检查

- URL: `GET /api/v1/health`
- 返回:

```json
{
  "message": "ok"
}
```

### 2) AI 对话（主链路）

- 推荐 URL: `POST /api/v1/AI/chat`
- 请求体：

```json
{
  "session_id": "s001",
  "message": "你好",
  "model_type": "dashscope",
  "rag_mode": "auto"
}
```

- `model_type` 可选，支持 `dashscope` / `openai`，为空时按后端默认模型回退（`AI_DEFAULT_MODEL_TYPE`）。
- `rag_mode` 可选，支持 `auto` / `off`，默认 `auto`。

### 2.1) RAG 文档上传（异步索引）

- URL: `POST /api/v1/AI/rag/upload`
- Content-Type: `multipart/form-data`
- 表单字段：
  - `file`: 仅支持 `.txt/.md`
- 返回：
  - `doc_id`
  - `status=processing`

### 2.2) RAG 文档列表

- URL: `GET /api/v1/AI/rag/docs`
- 返回当前用户上传文档及索引状态（`processing/ready/failed`）。

### 2.3) RAG 文档删除（可选）

- URL: `DELETE /api/v1/AI/rag/docs/:doc_id`
- 删除当前用户指定文档，并清理对应向量分块索引。

- 成功返回：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "session_id": "s001",
    "reply": "你好！有什么可以帮你？"
  }
}
```

- 失败返回（示例）：

```json
{
  "code": 50000,
  "message": "服务繁忙，请稍后重试"
}
```

### 3) 用户登录（JWT + Refresh Token）

- 登录 URL: `POST /api/v1/user/login`
- 刷新 URL: `POST /api/v1/user/refresh`

登录请求体：

```json
{
  "username": "admin",
  "password": "123456"
}
```

登录成功响应（示例）：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "access_token": "xxx",
    "refresh_token": "xxx",
    "token_type": "Bearer",
    "expires_in": 900,
    "user": {
      "id": 1,
      "name": "管理员",
      "email": "admin@example.com",
      "username": "admin"
    }
  }
}
```

### 4) 配置说明

配置加载入口：

- 统一入口：`config.LoadAll()`（返回完整 `AppConfig`）；
- 启动入口：`config.MustLoad()`（在 `LoadAll` 基础上增加关键配置告警）；
- 全局访问：`config.SetConfig(appCfg)` + `config.GetConfig()`（仅用于装配期共享，不作为下层重新读环境变量的手段）。

- `AI_DEFAULT_MODEL_TYPE`: 默认模型类型（可选，默认 `dashscope`）
- `DASHSCOPE_API_KEY`: DashScope API Key（启用 `dashscope` 必填）
- `DASHSCOPE_BASE_URL`: DashScope OpenAI 兼容端点（可选，默认 DashScope）
- `DASHSCOPE_MODEL`: DashScope 模型名（可选，默认 `qwen-plus`）
- `OPENAI_API_KEY`: OpenAI API Key（启用 `openai` 必填）
- `OPENAI_BASE_URL`: OpenAI 兼容端点（可选，默认 `https://api.openai.com/v1`）
- `OPENAI_MODEL`: OpenAI 模型名（可选，默认 `gpt-4o-mini`）
- `AI_TIMEOUT_SECONDS`: 普通请求超时时间（秒，可选，默认 `90`）
- `AI_STREAM_TIMEOUT_SECONDS`: 流式请求超时时间（秒，可选，默认 `300`）
- `MYSQL_DSN`: 用户表连接串
- `REDIS_ADDR`/`REDIS_PASSWORD`/`REDIS_DB`: Refresh Token 存储
- `RABBITMQ_ENABLED`: 是否启用 RabbitMQ 异步落库（`true/false`）
- `RABBITMQ_URL`: RabbitMQ 连接串
- `RABBITMQ_CHAT_PERSIST_QUEUE`: 会话消息异步落库队列名
- `RABBITMQ_DIAL_TIMEOUT_SECONDS`: RabbitMQ 连接超时（秒）
- `RAG_ENABLED`: 是否启用 RAG（默认 `true`）
- `RAG_TOPK`: 检索 TopK（默认 `3`）
- `RAG_CHUNK_SIZE`: 分块大小（默认 `500`）
- `RAG_CHUNK_OVERLAP`: 分块重叠（默认 `80`）
- `RAG_UPLOAD_MAX_MB`: 上传大小上限 MB（默认 `10`）
- `RAG_QUERY_TIMEOUT_SECONDS`: RAG 检索超时秒数（默认 `8`）
- `RAG_INDEX_QUEUE`: RAG 索引任务队列名（默认 `aihelper.rag.index`）
- `RAG_EMBEDDING_DIMS`: 向量维度（默认 `128`）
- `RAG_MODEL_BASE_URL`: 远程向量服务 BaseURL（可选，空则使用 Ark 默认地址）
- `RAG_MODEL_API_KEY`: 远程向量服务 API Key（与 `RAG_MODEL_NAME` 同时配置时启用语义向量）
- `RAG_MODEL_NAME`: 向量模型/推理接入点 ID（endpoint）

启动后可通过 `config.GetConfig().RagModelConfig`（与 `config.GetConfig().RAG.RagModelConfig` 相同）读取上述三项。
- `RAG_ALLOWED_EXTENSIONS`: 允许扩展名（默认 `.txt,.md`）
- `RAG_WORKER_COUNT`: 索引消费者并发数（默认 `3`）
- `RAG_WORKER_PREFETCH`: 索引消费者 prefetch（默认 `10`）
- `JWT_SECRET`: JWT 签名密钥
- `JWT_ACCESS_MINUTES`: Access Token 过期分钟数（默认 15）
- `JWT_REFRESH_HOURS`: Refresh Token 过期小时数（默认 168）
- `AUTH_TIMEOUT_SECONDS`: 用户登录链路超时（默认 5）

## 启动方式

```bash
go run .
```

服务默认监听 `8080` 端口。请在 `backend` 目录下运行：

```bash
go run .
```

## MCP（Model Context Protocol）接入

当前已新增一个独立的 MCP Server（先提供天气查询工具，暂未对接 AI），并在后端启动时自动拉起 MCP Server + MCP Client 全局单例。

### 1) 后端内置启动（推荐）

在 `backend` 目录执行：

```bash
go run .
```

后端启动后会自动完成：

1. 启动 MCP Server（默认地址 `http://127.0.0.1:18081/mcp`）
2. 初始化 MCP Client（`initialize` + `notifications/initialized` + `tools/list`）
3. 将 MCP Client 单例注入 `sessionService`

已注册工具：

- `query_weather`
  - 入参：`city`（string，必填）
  - 出参：天气 JSON 文本（当前为 mock 数据，后续可替换为真实天气 API）

### 2) 独立验证（可选）

在 `backend` 目录执行：

```bash
go run ./cmd/mcp_client
```

该示例会自动启动 MCP Server 并调用天气工具：

1. 初始化全局 MCP Client
2. `tools/call(query_weather)`

## 后续建议

1. 在 `dao` 层替换为 MySQL/PostgreSQL 持久化会话记录。
2. 增加鉴权、限流、请求追踪中间件。
3. 增加多轮上下文管理（按 `user_id` + `session_id`）。

## 流式对话接口

- 路径：`POST /api/v1/AI/chat/stream`
- 请求体：与 `POST /api/v1/AI/chat` 一致（`session_id`、`message`、`model_type`）
- 返回：`text/event-stream`
- 事件约定：
  - `session`：首包下发 `session_id`（新会话场景用于前端立即绑定会话）
  - `delta`：模型增量输出片段
  - `done`：输出结束，包含完整 `reply` 与 `session_id`
  - `error`：输出过程失败

