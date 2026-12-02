# 浏览器回归测试

安装 Google Chrome，在 `web` 目录执行 `npm install` 和 `npm run test:e2e`。测试启动独立的本地 Vite 服务，模拟 API、AI 和实时连接，不访问业务数据库或付费模型。测试覆盖归类确认、部分失败、停止和重试、问题合并、评论移动、窄屏、滚动及键盘焦点。

自动流程用例覆盖启动后跨问题处理 / 智能分析页面共享同一任务、暂停仍锁定独立入口、继续、停止、重试、逐条结果、窄屏及自动报告入口。后端 `workflow_mysql_test.go` 使用 `GO_INTEGRATION_DSN` 指定的隔离 `plfx_go_it` 数据库验证真实事务；执行整个集成套件时，沿用 MySQL `127.0.0.1:33307` 和 `GO_INTEGRATION_REDIS=127.0.0.1:16379`。仅可指向测试实例，模型通过自定义 HTTP Transport 模拟。
