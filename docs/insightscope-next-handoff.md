# InsightScope 接手清单

## 接手状态

- 仓库位于 `E:/qdzl/personal/plfx-vue3/insight`，分支 `codex/insightscope-wiki-demo`。最新本地提交为 `2d38b36 feat(problems): 支持语义聚类与自动工单`，尚未推送。
- 本清单是未跟踪的交接文件。原交接文档是较早的快照。实施前核对 `git status --short --branch`、暂存区和最近提交。见 [原交接文档](insightscope-handoff.md) 和 [Agents.md](../Agents.md)。
- 阶段 A、B、C、D 均已完成并由用户验收。后续事项由用户另行授权。

## 已完成并验收

| 阶段 | 功能与证据 |
| --- | --- |
| A | 拆分问题处理页，提交 `20e195c`。 |
| B | Wiki 草稿生成、审核发布、互链与复发证据回写。真实 DeepSeek BYOK 用十组售后合成数据验收，10/10 份修改不超过三处即可发布，2 份零修改。用户已确认。评分原稿位于忽略目录 `go-backend/.local/wiki-demo-quality-review.md`，复跑方法见 [阶段 B 验证记录](wiki-stage-b-verification.md)。 |
| C | 数据页合并、智能分析入口迁移、两类报告、归类评估嵌入、AI 菜单和导航瘦身已验收。旧链接保留完整查询参数和锚点。提交 `33b5a31`、`dbab101`、`71df7e7`、`f4f706c`。详见 [阶段 C 验收报告](insightscope-slimming-verification.md)。 |
| D 第一项 | 语义搜索与复发匹配已完成，提交 `44b6943`。本地向量接入提交 `5e8aea2`。已用实际 Go API、隔离 MySQL 和 Chrome 页面验证，4 个改写查询首位命中，1 个无关查询为空，4 组预期复发均命中。确认关联后候选消失，原复发证据计数保持一致。 |
| D 第二项 | AI 情感分维度已完成，提交 `4f2d24c`。独立分析和自动流程复用 BYOK，写入质量与稳定性、功能与性能、易用性、价格促销、客服售后、物流交付六维。评论详情展示单条结果，监控台按维度汇总。总体情感继续独立保存，旧数据无维度时留空。 |
| D 最后一项 | 语义聚类与自动工单已验收并本地提交 `2d38b36`。入口为「问题处理 → AI → 语义聚类与工单」。对当前数据集最近 100 条已分析、未归类的负面评论分组。具备问题处理权限的成员可回查原评论、编辑标题并确认整组建单，系统复用同名问题卡片或新建待研判卡片。整组在同一事务写入，若候选已被归类则整组拒绝，保留原归属。此项无数据库迁移。 |

**阶段 D 全部完成。**

## 当前验证基线和本地环境

- 语义聚类与自动工单变更前的 Go 全量、前端 lint、构建和 Chrome 基线用例均通过。变更后在隔离 MySQL 上运行 `go test ./... -count=1 -timeout=5m` 通过，前端 lint、构建和 58 项 Chrome E2E 通过。Go 集成测试覆盖只读权限、跨数据集隔离、向量服务失败后重试、并发确认、重复提交和重跑空结果。回查旧评论时发现的空主题、关键词详情异常已修复并加入回归覆盖。
- 使用 E 盘本地 BGE、真实 Go API 和隔离 MySQL，在 1280px 桌面与 390px 移动端验收。8 条负面演示评论归成两组，每组 3 条，另有 2 条保持未归组。两组均成功建单，可回查原评论和工单证据。重新聚类没有可建单的组，只读成员看不到入口。第三方向量服务通过模拟接口验证。[页面验收结果](../go-backend/.local/cluster-stage-d/browser-results.json)、[桌面聚类预览](../go-backend/.local/cluster-stage-d/preview-desktop.png)、[移动端建单截图](../go-backend/.local/cluster-stage-d/confirmed-mobile.png)
- 情感分维度改前通过 Go 测试、前端 lint 和构建，Chrome E2E 57 项通过。改后隔离 MySQL 的 `go test ./... -count=1 -timeout=5m`、lint、构建、类型检查和 58 项 Chrome E2E 通过。实际 DeepSeek 的 6 条合成评论均符合预期，包括跨维度正负并存、同维度褒贬并存、中性和未提及留空。
- 前端在 `web` 运行 `npm run lint`、`npm run build`、`npm run test:e2e -- --workers=1`。Playwright 使用本机 Chrome。已有大分块提示。Go 测试在 `go-backend` 运行，MySQL 集成测试使用独立 `plfx_go_it`，通过 `GO_INTEGRATION_DSN` 注入。部署需运行迁移，最新为 [041](../go-backend/internal/migrations/sql/041_comment_sentiment_dimensions.sql)。迁移已在隔离库通过。
- 中文 BGE 模型权重、分词器和依赖在 E 盘 `go-backend/.local/semantic-demo`。用户要求模型文件继续放在 E 盘。服务以 `127.0.0.1:18765` 提供向量，已部署；接手时检查 `/health`。常规后端启动会读取本地配置并启动或复用服务，操作见 [README](../README.md)。DeepSeek 继续负责对话、评论分析和 Wiki 草稿。DeepSeek 官方 Embeddings 实测 404。
- E 盘忽略目录中的浏览器 [结果](../go-backend/.local/semantic-demo/browser-results.json) 和截图可供参考；它们以及 BYOK 配置属于本机资料，迁移会话前确认能访问。密钥留在本地配置。
- 当前语义检索按请求计算向量，最多考虑最近更新的 100 条有权限访问的候选，最多返回 10 条。本地 BGE 的搜索阈值为 0.55，复发阈值为 0.80。这是演示样本实测的参数。复发匹配是人工确认的 Wiki 互链，复发反馈计数来自已有证据流程。

## 后续事项

仓库已有清理候选、实时 Redis 投递和生产数据对账等独立事项。它们不是已授权的下一项。情感分维度只在新分析时写入，历史评论的批量回填也未安排。

## 可直接交给下一位 AI

> 在 `E:/qdzl/personal/plfx-vue3/insight` 接手 InsightScope。先读本清单、原交接文档和 Agents.md，核对分支、提交与工作树。阶段 A 至 D 均已验收。阶段 D 最后一项「语义聚类 + 自动工单」已本地提交 `2d38b36`，尚未推送。保留未跟踪的接手清单和 E 盘模型文件，后续工作等用户授权。
