# AIHelper

全栈 AI 对话助手示例项目：**Go（Gin）后端** + **Vue 3 前端**，支持多模型（DashScope / OpenAI 兼容）、JWT 鉴权、可选 RAG 文档检索、RabbitMQ 异步落库与索引、以及内置 MCP（Model Context Protocol）服务端与客户端。

适合作为学习或二次开发的脚手架，也可直接 fork 到 GitHub 使用。

## 仓库结构

| 目录 | 说明 |
|------|------|
| [`backend/`](backend/) | Go 服务：HTTP API、AI 对话、用户认证、RAG、MQ 消费者、MCP |
| [`AIHelper-front/`](AIHelper-front/) | Vue 3 + TypeScript + Vite：登录 / 注册与聊天工作台 |

## 技术栈概览

**后端**

- Go（模块名 `AIHelper`，见 [`backend/go.mod`](backend/go.mod)）
- Gin、GORM（MySQL）、Redis（Refresh Token、RAG 向量存储等）
- 可选 RabbitMQ：聊天消息异步持久化、RAG 索引任务队列
- DashScope / OpenAI 兼容 API；可选远程向量嵌入或哈希回退嵌入
- 内置 MCP Server（示例：天气查询工具）与全局 MCP Client

**前端**

- Vue 3、TypeScript、Vue Router、Vite
- 开发时代理 `/api` 到本地后端

## 快速开始

### 1. 准备环境

- **Go**：与 `backend/go.mod` 中版本一致或更高（当前声明为 Go 1.25.x）
- **Node.js**：18+（前端）
- **MySQL / Redis**：按后端环境变量配置（详见下文）
- **RabbitMQ**（可选）：启用异步落库与 RAG 索引队列时需配置

### 2. 后端

在 [`backend/`](backend/) 目录：

1. 复制环境变量模板并填写密钥与连接串：

   ```bash
   cd backend
   cp .env.example .env
   ```

2. 按需配置 `.env`（常见项包括 `MYSQL_DSN`、`REDIS_ADDR`、`JWT_SECRET`、模型相关 `DASHSCOPE_*` / `OPENAI_*`、`RABBITMQ_*`、`RAG_*` 等）。完整说明见 [`backend/README.md`](backend/README.md)。

3. 启动：

   ```bash
   go run .
   ```

默认监听 **http://localhost:8080**。

### 3. 前端

在 [`AIHelper-front/`](AIHelper-front/) 目录：

```bash
cd AIHelper-front
npm install
npm run dev
```

开发环境默认通过 Vite 将 `/api` 代理到 `http://localhost:8080`。生产构建见 [`AIHelper-front/README.md`](AIHelper-front/README.md)。

## 主要能力（摘要）

- **健康检查**：`GET /api/v1/health`
- **AI 对话**：`POST /api/v1/AI/chat`；流式：`POST /api/v1/AI/chat/stream`
- **用户**：登录、注册、刷新 Token（JWT + Refresh）
- **RAG**：文档上传、列表、删除；异步索引与检索（可配置 TopK、分块等）
- **MCP**：后端启动时拉起 MCP 服务与客户端，供会话层扩展工具调用

请求/响应约定、错误码与更多接口说明见 [`backend/README.md`](backend/README.md) 与 [`backend/document/接口文档.md`](backend/document/接口文档.md)。

## 文档索引

| 文档 | 内容 |
|------|------|
| [backend/README.md](backend/README.md) | 后端结构、环境变量、API、MCP、流式约定 |
| [AIHelper-front/README.md](AIHelper-front/README.md) | 前端路由、构建与接口对接 |
| [backend/document/接口文档.md](backend/document/接口文档.md) | 接口文档 |
| [backend/document/配置统一规范.md](backend/document/配置统一规范.md) | 配置加载规范 |
| [backend/document/MCP功能接入说明.md](backend/document/MCP功能接入说明.md) | MCP 接入说明 |

## 开源与协作

欢迎 Issue / PR。若仓库尚未包含 `LICENSE`，请自行添加许可证文件以明确使用条款。

---

**提示**：敏感信息（API Key、数据库密码等）请只放在本地 `.env` 中，勿提交到 Git；仓库已忽略 `.env`（见根目录 [`.gitignore`](.gitignore)）。
