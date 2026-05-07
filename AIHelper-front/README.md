# AIHelper 前端

Vue 3 + TypeScript + Vue Router，提供**独立登录页**与**聊天工作台**，对接 Go 后端用户与 AI 接口。

## 页面路由

| 路径 | 说明 |
|------|------|
| `/login` | 登录 / 注册（动效与玻璃拟态样式） |
| `/chat` | 聊天主界面（需已登录，本地存有 access token） |
| `/` | 重定向到 `/chat`（未登录会被路由守卫带到 `/login`） |

## 环境要求

- Node.js 18+
- 后端 `http://localhost:8080`（开发时由 Vite 代理 `/api`）

## 快速开始

```bash
npm install
npm run dev
```

## 构建与部署

```bash
npm run build
```

产物在 `dist/`。生产环境需将 `/api` 反向代理到后端，或设置 `VITE_API_BASE_URL` 为后端根地址。

## 主要接口

- `POST /api/v1/user/login`、`/register`、`/refresh`（见 `src/api/auth.ts`）
- `POST /api/v1/AI/chat`（见 `src/api/chat.ts`，带 `Authorization: Bearer`）

## 结构说明

```
src/
├── router/index.ts      # 路由与登录守卫
├── views/
│   ├── LoginView.vue    # 登录 / 注册页
│   └── ChatView.vue     # 聊天布局（侧栏 + 主区域）
├── components/
│   └── ChatPanel.vue    # 消息列表与输入区
├── api/
│   ├── auth.ts
│   ├── chat.ts
│   └── config.ts
└── main.ts
```
