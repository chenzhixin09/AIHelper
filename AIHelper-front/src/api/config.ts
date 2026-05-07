/**
 * API 基础配置
 * 开发时 vite 代理 /api 到 localhost:8080，生产环境需配置 VITE_API_BASE_URL
 */
export const API_BASE_URL =
  import.meta.env.VITE_API_BASE_URL || ''
