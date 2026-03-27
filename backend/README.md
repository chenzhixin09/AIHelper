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
  "model_type": "dashscope"
}
```

- `model_type` 可选，支持 `dashscope` / `openai`，为空时按后端默认模型回退（`AI_DEFAULT_MODEL_TYPE`）。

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

