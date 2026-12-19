# InsightScope 阶段 C 收尾验收

## 导航与视图

任务 0 的原始报告未找到。以任务清单交接记录所用的阶段 A 前提交 `482d32f` 为基线，视图统计包含兜底页。

| 指标 | 阶段 A 前 | C10 工作树 |
| --- | ---: | ---: |
| 桌面页面入口，管理员 | 11 | 8 |
| 桌面页面入口，普通成员 | 9–10 | 7 |
| 移动底栏直达页面 | 5–6 | 4 |
| Vue 视图文件 | 12 | 11 |
| Vue 视图总行数 | 4,196 | 2,516 |
| ProblemsView.vue 行数 | 1,229 | 380 |

入口数按可达页面统计，主题和退出不计。最终按任务 9 的明细保留「设置」与「成员管理」两个页面入口。将两者按路线图合为一个管理组计数时为 7 组。移动端的舆情报告、告警中心、设置及管理员的成员管理位于「更多」。

## 清理候选

以下是引用搜索结果，删除需另行决定。后端路由的外部调用方无法通过仓库内搜索完全判断。

| 候选 | 引用证据与当前入口 |
| --- | --- |
| 前端整文件 CSV 解析器 `parseCsv` | `rg -n '\bparseCsv\b' web/src web/e2e` 仅返回 [csv.ts](../web/src/lib/csv.ts) 中的注释和定义。当前导入组件复用同文件的表头解析与模板下载，并用异步预检。 |
| 同步批次 API 封装 `createImportProject`、`appendImportBatch`、`listImportBatches` | `rg -n -e createImportProject -e appendImportBatch -e listImportBatches web/src web/e2e` 仅返回 [api.ts](../web/src/api/api.ts) 的定义。当前导入记录使用 `import-jobs`。 |
| 好评切换、手动移入好评、当前页归类来源筛选 | `rg -n -e switchCategory -e reviewFilter -e praiseMoveTarget -e 移入好评 web/src` 命中 [ProblemCardList.vue](../web/src/components/problems/ProblemCardList.vue)、[ProblemCommentPanel.vue](../web/src/components/problems/ProblemCommentPanel.vue) 和问题页接线。其 UI 已停用，保留为退役候选。AI 自动归类、AI 建议及评估中的好评判断仍在使用。 |
| 后端同步导入批次接口 | `rg -n -e import-batches -e import-jobs web/src go-backend/internal/api/router.go` 显示同步路由仅对应上面的未调用封装。异步接口负责现有页面。同步接口和既有调用协议均保留。 |
| 旧人工标注接口 `classification-labels` | `rg -n -e classification-labels -e classification-runs web/src go-backend/internal/api/router.go` 中，旧路径只出现在后端路由，前端评估使用 `classification-runs`。 |
| 旧重放停止接口 `simulate/stop` | `rg -n -e simulate/stop -e stopSimulation web/src web/e2e go-backend/internal/api` 只返回后端路由与处理器。 [useReplay.ts](../web/src/composables/useReplay.ts) 使用现行重放控制。 |

## 回归结果

- 改动前的工作树通过 Go 全量测试、前端 lint、构建和 54 项 Chrome E2E。
- 改动后通过 `npm run lint`、`npm run build` 和 56 项 Chrome E2E。仍有原有的 ChartGrid 分块大小提示。
- 在新建隔离 MySQL 库中运行 `go test ./... -count=1 -timeout=5m -v` 并通过。覆盖导入批次、评估、自动流程及 Wiki 生命周期等集成用例。需要真实 BYOK 的 Wiki 草稿质量用例按原配置跳过。

| 项目 | 验证结果 |
| --- | --- |
| 登录 | Chrome 模拟错误密码和正确密码，分别显示错误并进入应用。 |
| CSV 导入 | Chrome 验证字段映射、预检、无效行提示、异步进度、重复统计与历史恢复。隔离 MySQL 补测通过真实预检与导入处理器处理 3 行，实际写入 1 行、跳过 1 条重复、记录 1 条无效。 |
| 问题卡片处置 | Chrome 验证状态与备注保存、评论归属、合并和处理记录。归类评估中的人工标注单独保存。 |
| AI 分析与整理 | Chrome 从统一菜单验证自动分析、整理建议、研判草稿、Wiki 草稿和未配置模型时的限制。自动任务暂停、恢复、停止和跨页进度通过回归。 |
| 归类评估 | 抽样、标注、准确率更新和只读权限通过 Chrome 回归，隔离 MySQL 通过评估集成测试。 |
| 告警与定位 | Chrome 从移动导航进入告警中心，选择数据集并打开触发评论与问题链接。隔离 MySQL 补测用导入评论触发关键词告警，证据接口返回原评论。 |
| 两种报告 | Chrome 验证生成、历史、流式停止、旧报告链接和 Markdown 下载。 |
| 演示模式 | Chrome 验证默认关闭及开关持久化，并在开启后创建内置场景、播放、暂停和重播。 |
| 旧路由 | `/datasets`、`/import`、`/comments`、`/analysis`、`/quality` 均通过带数据集和锚点的跳转验证。 |
| 移动导航 | 生产构建在 1280px 和 390px 抽查通过。验证 AI 菜单、模型设置入口、好评控件退役和旧路由。移动端验证「更多」及成员管理的权限边界。 |

浏览器使用模拟 API 和模型。异步导入补测直接调用处理器，Redis 投递未接入。生产评论总数未做实库前后对表，真实 BYOK 草稿质量仍待单独验收。

## 文件改动

按文件迁移配对统计，C6 到 C10 共删除 159 行，包含被替换的代码与文档行。

- 评估与 AI 入口涉及 `ProblemsView.vue`、`WorkflowPanel.vue`、`ProblemTriageDraft.vue`、`ProblemDetailPanel.vue`、`ProblemWikiPanel.vue`。原 `QualityView.vue` 迁为 `ProblemQualityPanel.vue`。
- 好评控件和筛选涉及 `ProblemAiAssist.vue`、`ProblemCardList.vue`、`ProblemCommentPanel.vue`、`useProblems.ts`。
- 导航和兼容链接涉及 `SiteLayout.vue`、`router/index.ts`、根目录与售后演示的 `README.md`。
- 回归用例涉及 `data.spec.ts`、`problem-triage.spec.ts`、`problems.spec.ts`、`wiki.spec.ts`、`navigation.spec.ts`。
