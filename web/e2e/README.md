# 浏览器回归测试

在 `web` 目录安装依赖和 Google Chrome，执行 `npm run test:e2e`。用例启动本地 Vite，使用模拟 API 和模型响应。

- `problems.spec.ts` 覆盖问题处理、管理员删卡、切换卡片时的列表滚动、自动任务控制与处理权限。
- `problem-triage.spec.ts` 覆盖研判草稿、原文引用、失败恢复及手动保存。

后端另保留评论处理、自动分析和归类评估的 MySQL 集成测试。设置 `GO_INTEGRATION_DSN` 时仅使用隔离的 `plfx_go_it` 测试库。未配置时跳过对应测试。
