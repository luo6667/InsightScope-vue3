# Go 后端运行说明

## 评论重放

升级先执行 `go run ./cmd/migrate` 应用 036、037，再重启 API。评论重放由 API 执行；一键 AI 自动分析仍需单独运行 Worker。新表保存每个账号、每个评论集的最新一轮，不修改原评论、情感分析和正式告警。旧模拟器没有保存完成记录，升级后需从新一轮开始。

- 首次播放、暂停、继续、重播使用不同状态。继续保留位置；重播清零本轮统计，固定当时评论、情感结果与启用的告警规则。播放中或暂停后重播由前端居中确认，播完后直接重播。
- 离开页面不会停止，切页、刷新和同账号多标签页通过服务端快照恢复。所有控制均要求评论集查看权限，并从当前会话取账号；不会接受客户端指定其他账号。撤权时后台暂停，删除成员或评论集时清理对应快照。
- 正常播放时，每条评论提交后通过当前账号的私有 Socket.IO 房间推送，最新评论从顶部逐条进入，旧评论平滑下移并在固定区域裁切。实时连接不可用时使用快照兜底，批量到达的新评论依次展示；刷新或切页回来直接恢复保存的结果，不重新播放历史。
- 最近 20 条已播放评论中，只用已分析且情感有效的评论计算负面率，并展示覆盖数；没有有效结果时为空。模拟告警累计计数，最近显示 3 条；关闭卡片不减少累计数，不写入告警中心或发送系统通知。告警冷却按评论时间计算，倍速不改变同一数据和规则的结果。
- API 中断或运行实例失联后，10 秒执行租约到期即恢复为暂停；不会自动重新播放。MySQL 保留位置、窗口、告警与最近评论，不受原 Redis 10 分钟过期限制。结果保留至主动重播或删除，后台存储错误不会冒充播放完成。

`GET /api/datasets/:id/simulate` 读取当前账号快照；POST 子路径 `start`、`pause`、`resume`、`replay`、`speed`、`dismiss` 控制播放。旧 `stop` 子路径映射为暂停。除首次播放和待机调速外，请传当前 `generation`；过期轮次返回 409，不允许旧请求重置新一轮。响应为完整快照，`revision` 单调递增，前端拒绝较旧响应。重播接口不接受客户端的统计结果或评论快照。

## AI 分类评估与基础运行

AI 分类评估升级需先显式执行 `go run ./cmd/migrate`，应用 032–035，再重启 API 和 Worker。035 **清除旧人工质检答案、审核人和审核时间**；部署前备份 `classification_labels`，旧样本快照、评论、类型和实际关联均保留。新页面只评估升级后的原始 AI 轮次。

评估接口位于 `/api/datasets/:id/classification-runs`：GET 返回轮次，POST 初始化或重试辅助轮次；`/:runId` GET 返回指标和每页 10 条样本；`/:runId/sample` POST 抽取最多 150 条有效预测；`/:runId/predictions/:predictionId` PATCH 保存独立人工答案；`/:runId/close` POST 结束辅助轮次。读取要求查看权限，写入要求处理问题权限。`problem-ai` 的可选 `evaluation` 指定轮次及评论 ID，服务端用快照构造提示并直接记录模型原响应。建议确认的可选 `evaluationRunId` 只关联未编辑的新类型，不改原答案。

同配置重试保留有效预测；换模型、端点或温度新建轮次。`accuracy: null` 表示暂无人工核对；失败请求单独计数。合并仅在人工核对时参与比较，之后不重算已确认分数。旧 `classification-labels` / `classification-quality` 接口暂保留兼容，不参与新轮次准确率，前端不再调用。

Go + Gin + GORM 后端使用原有 MySQL 表，Redis 负责 Asynq 队列、统计缓存、实时广播和限流。API、Worker、Scheduler 是三个独立进程；Vue 仍用 Node.js 运行 Vite。个人登录会话替代原先的全局访问口令。迁移和验证详情见 [验证记录](VERIFICATION.md)。

成员权限按评论集配置。管理员在「成员管理」为处理人员勾选查看、编辑评论、处理问题、追加导入、运行分析、管理告警和生成报告。操作权限必须附带查看权限；新建和现有处理人员初始均无授权。手动启动 API 前先执行 `go run ./cmd/migrate`，新增的 `dataset_permissions` 表及导入预检绑定字段由增量迁移创建，旧评论和账号数据不会重建。

普通人员的可授权权限如下，均只作用于所授权的评论集：

| 权限 | 授权后可执行 |
| --- | --- |
| 查看（`view`） | 查看评论、监控统计、问题与好评、处理历史、分析任务、报告及告警；筛选和导出；播放、暂停、继续、重播和调速个人评论重放 |
| 编辑评论（`edit_comments`） | 人工修改情感、情感分数和主题 |
| 处理问题（`manage_problems`） | 创建、改名、合并类型；关联、移出、移动和批量归类评论；AI 整理；更新状态、优先级、负责人、时间与备注；排除复发提示；人工质检抽样及标注 |
| 追加导入（`append_import`） | 向已有评论集追加评论；查看导入批次，创建、查看、取消和重试导入任务；管理已有 URL 数据源抓取 |
| 运行分析（`run_analysis`） | 单独分析情感、主题和关键词；暂停、恢复、取消及清空分析结果 |
| 管理告警（`manage_alerts`） | 创建、修改和删除告警规则，确认告警 |
| 生成报告（`generate_reports`） | 生成处理报告和 AI 报告，保存或删除 AI 报告 |

一键自动分析的启动、暂停、继续、停止和重试同时要求查看、运行分析、处理问题和生成报告四项权限；查看进度、逐条结果和历史报告只需查看权限。调用模型另需当前账号在当前浏览器保存有效的模型配置，已有任务的暂停、继续和停止不要求重新提供 Key。

所有已登录成员都可管理自己的浏览器模型设置和主题，查看内置场景介绍及成员基本资料（例如选择负责人时使用）；不能创建或停用账号、修改权限、新建评论集或删除评论集，这些操作仍限管理员。成员不能查看其他账号的模型 Key。归类评估接口按查看／处理问题权限授权；有评论集查看及处理问题权限的员工会在桌面侧栏和移动导航中看到质检入口。评估页面在仅有查看权限的评论集下只读，抽样和标注仍需处理问题权限。

监控台词云直接汇总当前时间筛选范围内已分析评论保存的关键词，不再使用自定义词典或按原文匹配固定词表，也不再仅取最近 1,000 条评论。同一关键词每条评论最多计一次，展示关联评论数最多的 20 个词；未分析评论不参与词云。已分析但没有关键词的历史记录不会自动回填或改写。设置页不再提供关键词词典。

在「问题处理 → 选中问题 → 已解决」填写修复实际生效时间和处理说明。“已解决”为人工处理状态，不代表已验证修复效果，不再展示修复前后趋势。后续新入库、发生时间不早于修复生效时间的已分析负面评论，在关联到该问题时触发待核查提醒；提前导入的评论、补录的修复前评论、好评和未知情感不触发。提醒提供原评论入口，人工决定重新处理或填写依据排除当前待核查反馈。排除后同一证据不重复提示，新证据仍可触发；移出、删除证据会清理提醒，类型合并不回溯产生提醒。监控台「时段对比」仍用于整个评论集的两个自选时段。

评论重放不再要求管理员身份，复用查看权限，后端对播放、停止和调速统一校验授权。当前自动任务运行或暂停时，与其冲突的独立分析、归类和类型修改仍会临时锁定；授权并不绕过任务互斥。

当前接口：

| 路径 | 行为 |
| --- | --- |
| `GET /healthz` | 检查 MySQL 连通性 |
| `GET /readyz` | 检查 MySQL 与 Redis 连通性；任一不可用返回 503 |
| `GET /api/auth/status` | 返回账号登录和首次初始化状态 |
| `POST /api/auth/login`、`GET /api/auth/me`、`POST /api/auth/logout` | 登录、恢复会话、退出 |
| `GET/POST/PATCH /api/users[/:userId]` | 成员列表、管理员创建和停用账号 |
| `DELETE /api/users/:userId` | 管理员删除其他成员；清除会话和授权、取消问题指派，保留评论与处理历史；不能删除自己 |
| `GET /api/datasets/:id/problems/:problemId/comparison` | 问题时段对比，必填 `fromA/toA/fromB/toB`，返回各时段全部评论、问题关联数、未归类数和占比；仅需查看权限 |
| `GET /api/datasets` | 返回数据集列表和评论计数 |
| `POST /api/datasets` | 创建内置场景、导入评论或创建定时抓取数据集 |
| `GET /api/scenarios` | 返回三个内置场景的名称、说明和评论数量 |
| `GET /api/datasets/:id` | 返回数据集详情和评论计数 |
| `DELETE /api/datasets/:id` | 在事务中删除数据集及关联的评论、分析任务和告警记录 |
| `GET /api/datasets/:id/comments` | 评论分页、时间、情感、主题及文字筛选 |
| `GET /api/datasets/:id/comments/:cid` | 查询一条评论及来源链接，供问题与报告引用跳转 |
| `POST /api/datasets/import-batches` | 创建导入产品并保存首批评论 |
| `GET/POST /api/datasets/:id/import-batches` | 查看导入批次或向同一产品追加评论 |
| `POST /api/import-previews`、`POST /api/import-jobs` | 字段映射预检并创建 5 万行以内的异步导入任务 |
| `GET/POST /api/import-jobs/:jobId[/cancel\|/retry]` | 查询、取消、重试导入任务 |
| `GET /api/datasets/:id/import-jobs` | 最近导入任务 |
| `GET/POST /api/datasets/:id/problems` | 查询或新建问题卡片 |
| `POST /api/datasets/:id/problems/organize` | 按主题、规则和相似文本整理未归类评论 |
| `GET /api/datasets/:id/problems/unassigned` | 分页查看未归类评论 |
| `GET/PATCH /api/datasets/:id/problems/:problemId` | 问题详情、评论和变更记录；更新状态、负责人、截止时间、实际生效时间与备注 |
| `POST /api/datasets/:id/problems/:problemId/recurrence/dismiss` | 人工排除疑似复发并记录依据 |
| `GET/POST/PATCH /api/datasets/:id/classification-labels`、`GET /api/datasets/:id/classification-quality` | 人工抽样标注与归类质量评估 |
| `POST/DELETE /api/datasets/:id/problems/:problemId/comments[/:commentId]` | 手动归入或移出评论 |
| `GET/POST /api/datasets/:id/problem-reports` | 生成并查看问题处理报告的指标与引用快照 |
| `PATCH /api/datasets/:id/comments/:cid` | 人工修正评论情感与主题 |
| `GET /api/datasets/:id/export` | 按列表筛选条件导出完整 CSV 或 JSON |
| `GET /api/datasets/:id/stats` | 情感、主题、趋势和关键词统计 |
| `GET/POST/DELETE /api/datasets/:id/reports[/:reportId]` | AI 周报历史保存在 MySQL；按数据集查询、保存、删除 |
| `GET /api/datasets/:id/analysis` | 返回数据集最新分析任务，尚无任务时返回 `null` |
| `POST /api/datasets/:id/analysis` | 加密保存用户配置并投递分析任务 |
| `POST /api/datasets/:id/analysis/pause` | 暂停运行中任务 |
| `POST /api/datasets/:id/analysis/resume` | 恢复暂停任务并重新投递 |
| `POST /api/datasets/:id/analysis/cancel` | 取消任务并清除加密凭据 |
| `POST /api/datasets/:id/analysis/reset` | 清除任务与分析结果并发布重置事件 |
| `POST /api/datasets/:id/workflows` | 使用模型配置启动固定未归类范围的自动分析、归类及报告任务 |
| `GET /api/datasets/:id/workflows/current` | 最新自动任务、阶段、进度、失败数及报告引用，不返回敏感配置 |
| `POST /api/datasets/:id/workflows/:workflowId/:action` | `pause`、`resume`、`stop`、`retry`；重试需重新提交模型配置 |
| `GET /api/datasets/:id/workflows/:workflowId/items?page=1` | 每页 20 条固定范围内的逐条处理结果 |
| `POST /api/datasets/:id/feed/start` | 启用定时抓取并立即抓取一次 |
| `POST /api/datasets/:id/feed/stop` | 停止后续定时抓取 |
| `POST /api/datasets/:id/feed/pull` | 立即抓取，返回新增条数及是否因互斥锁跳过 |
| `POST /api/datasets/:id/simulate/start` | 按时间顺序重放评论，速度默认 5、范围 1–20 |
| `POST /api/datasets/:id/simulate/stop` | 停止当前重放并发布状态事件 |
| `POST /api/datasets/:id/simulate/speed` | 播放期间调整速度 |
| `GET /api/alerts/rules` | 返回告警规则，可按数据集筛选 |
| `POST /api/alerts/rules` | 创建告警规则 |
| `PATCH /api/alerts/rules/:id` | 修改告警规则 |
| `DELETE /api/alerts/rules/:id` | 删除告警规则 |
| `GET /api/alerts` | 返回告警列表，可按数据集筛选并设置 `limit`、`skip` |
| `GET /api/alerts/:id/context` | 查询告警触发评论和关联的问题卡片 |

评论列表和导出支持可选 `problemId`，与 `from/to` 一起筛选当前关联的反馈；问题必须属于当前评论集且未合并，不能选择好评类型。问题对比按评论发生时间（含两端）统计，不额外筛选情感；分母为同期全部评论，包含好评和未归类。没有同期评论时占比为 `null`，有评论而无该问题反馈时为 `0`。对比读取同一事务快照并绕过情感统计缓存；归入、移出和合并后重新查询即可看到当前归属。
| `PATCH /api/alerts/:id/ack` | 确认告警 |
| `POST /api/ai` | 使用用户配置的模型转发 SSE 流式报告 |

CSV 批次导入可在同一 `imported` 数据集上反复执行：优先按 `sourceId` 去重，否则按评论内容、作者和平台生成去重键。空内容、非法来源链接或时间、超长字段作为无效行记入批次，不中断其他有效行。自动整理只提供候选分组；对于有情感标签的评论，新建卡片还需出现投诉线索，避免把重复短好评直接建成问题。人工可移入和移出评论；手动修改卡片标题后，后续批次仍按保存的分组键归入原卡片。问题处理报告不调用 AI，保存生成时的处理指标、负责人、截止时间、最近处理历史、每张卡片最多 3 条评论引用及外部来源链接。告警记录触发时的评论 ID，历史告警没有该记录时显示触发时间附近的样本并明确标注。

异步导入的 CSV 暂存在 `IMPORT_STAGING_DIR`，API 与 Worker 必须能访问同一路径。成功任务会立即删除暂存文件；失败或取消的任务保留文件供重试，7 天后在 API 启动或再次上传时清理。未确认的预检文件 24 小时后清理；批次统计和任务记录仍保留在 MySQL。

## 本地启动（PowerShell）

先启动 MySQL 和 Redis。若 PowerShell 提示符已以 `go-backend>` 结尾，直接运行：

```powershell
.\start.cmd
```

首次运行还要在 `go-backend` 目录交互创建管理员（密码不会回显）：

```powershell
go run ./cmd/create-admin
```

管理员登录后可在「成员管理」创建处理人员。旧 `ACCESS_TOKEN` 不再授权实际运行的 API；已有数据和旧问题记录保留，旧记录的操作者显示为“历史操作”。

完整合成售后案例在 [`demo-data/after-sales`](demo-data/after-sales/README.md)，运行 `go run ./cmd/seed-demo -seed` 可写入 MySQL。CSV、处理时间线和改善幅度都明确标注为合成演示；不要将其表述为真实业务成效。真实中文评论来自 [OpenModels/Chinese-Herbal-Medicine-Sentiment](https://huggingface.co/datasets/OpenModels/Chinese-Herbal-Medicine-Sentiment)（数据卡标注 MIT 许可）：在 `go-backend` 目录运行 `python scripts/prepare_public_case.py`，默认通过官方分页接口导出 1,500 条**多商品样本**到 `.local/public-case-sample.csv`，不需额外 Python 包。脚本还会生成同名 JSON，记录来源和标签分布；原始评论不提交到仓库。每条 CSV 的 `sourceUrl` 指向公开数据集 API 中对应的一行，可核对导出原文；公开数据集没有原电商平台的评论直达链接。默认样本混合多个商品，自动卡片必须人工核对，不适合宣称某一个商品的业务结论。需要单个商品案例时可运行 `python scripts/prepare_public_case.py --single-product`，但需先安装 Python `datasets` 包并下载全量数据。来源数据的情感标签来自原平台评价分类，不能作为本项目模型准确率的独立真值。

从项目根目录运行则使用 `.\go-backend\start.cmd`。脚本会编译 Go 程序、执行可重复的增量迁移，并在后台启动 API、Worker、Scheduler。首次运行会在被 Git 忽略的 `go-backend/.local/analysis.key` 中生成密钥，之后复用同一密钥；不要删除该文件，否则未完成分析任务无法解密。日志保存在 `.local/logs/`。启动成功会显示 `Go backend is ready at http://localhost:5176`。再次运行会提示服务已启动。

在 `go-backend` 目录手动执行 `go run ./cmd/api` 或 `go run ./cmd/worker` 时，本地开发模式也会读取同一份 `.local/analysis.key`。生产模式仍须显式设置 `ANALYSIS_ENCRYPTION_KEY`。没有密钥文件时先运行 `start.cmd`，不要为已有分析任务另生成不同密钥。

```powershell
.\stop.cmd
```

其他连接参数可通过当前终端环境变量覆盖，名称见 [.env.example](.env.example)；模板不会自动加载。首次用于其他现有数据库前先备份数据库，脚本中的迁移创建新表、添加问题分组键列并回填旧导入评论的来源记录，不清空或重建旧表。前端仍在 `web/` 运行 `npm install`、`npm run dev`，访问 `http://localhost:3000`。Vite 将同源的 `/api` 与 `/socket.io` 转发到默认 `http://localhost:5176`，可通过 `API_TARGET` 修改后端目标。`GET /healthz` 检查 MySQL，`GET /readyz` 同时检查 MySQL 和 Redis。

`NODE_ENV=production` 或 `GO_ENV=production` 时，API 会拒绝默认 MySQL 密码、缺少 CORS 来源或关闭限流。登录会话放在 HttpOnly Cookie 中；跨来源请求只允许 `CORS_ORIGIN` 列出的地址。

新增的版本化数据库变更通过 `go run ./cmd/migrate` 手动执行。当前功能使用 `dataset_reports`、`import_batches`、`comment_origins`、`problem_cards`、`problem_comment_links`、`problem_events`、`problem_reports` 和 `alert_evidence`；旧表保留，执行前仍应备份现有 MySQL。`dataset_versions` 在评论写入、编辑、分析写回或重置的同一事务内推进，统计缓存键同时包含数据版本及完整查询条件；Redis 故障时统计从 MySQL 计算。后台分析加密主密钥仅由服务端环境变量 `ANALYSIS_ENCRYPTION_KEY` 提供，不能写入前端环境变量或提交到 Git。分析任务投递到 Asynq 队列时只放任务 ID，凭据不进入 Redis。

`POST /api/datasets/:id/reports` 为原 AI 周报提供幂等 `sourceKey`，前端首次打开报告页会把已有浏览器历史迁入数据库。

Socket.IO 采用 [zishang520/socket.io](https://github.com/zishang520/socket.io) 的 Go 服务端，保留 `join-dataset` / `leave-dataset` 和数据集房间；新连接通过个人会话 Cookie 鉴权。`internal/realtime` 中的旧客户端互通测试仍覆盖原协议。`CORS_ORIGIN` 可配置逗号分隔的允许来源。API 已订阅 Redis 实时事件频道并转发到数据集房间，后台分析 Worker 和抓取流程会发布进度及状态事件。

Scheduler 每分钟投递到期的抓取任务，并从 MySQL 补投 Redis 中丢失的未完成分析任务。补投使用固定 Asynq 任务 ID，已有任务不会重复入队。

一键自动分析使用 `workflow` 队列，启动时仅快照未归类评论；只分析其中尚未分析的评论，再自动归入问题或好评，最后保存 AI 总结与实际处理数量、原文引用。问题处理和智能分析页共用任务进度与控制。暂停会完成当前批次，停止会阻止后续写入并保留已完成结果；重试不重做成功项，不扩充评论范围。部分完成的历史报告保留，每次显式重试生成独立报告。未确定归类的评论留待人工处理。

自动任务运行及暂停时，服务端拒绝独立分析、重置分析、手动归类、移动和类型修改等冲突操作；导入、读取、导出、人工质检和单独生成报告仍可用。独立报告会记录阶段性快照提示。创建及控制需要查看、分析、处理问题和生成报告四项权限，Worker 写入前重新检查发起人权限；凭据仅加密保存在 MySQL，终态清除，Redis 只有任务 ID。

升级后需要先运行 `go run ./cmd/migrate` 应用 030、031 迁移，再重启 API、Worker、Scheduler（三者使用相同加密密钥）。可在 `go-backend` 执行 `.\stop.cmd` 后 `.\start.cmd`，启动脚本会先迁移。自动任务由 API、Worker 启动及 Scheduler 每分钟恢复；队列归档但数据库仍待执行的任务也会补投，重复 Worker 由 MySQL 连接锁互斥。

### 批量归类参考资料测评

自动任务可在原有批量归类请求中附上同一数据集的已发布 Wiki 和人工确认样例。每条评论最多引用一篇 Wiki 和一个样例，同批重复资料合并。情感分析和模型请求次数保持原有行为。完成对照后，在执行自动任务的 Worker 上设置 `WORKFLOW_CLASSIFICATION_REFERENCES=1` 可启用。

归类质量支持按问题卡片核对全部关联反馈，人工答案可以作为后续归类参考。Wiki 详情展示关联反馈的已核对进度以及归类对照可用的不同原文数。AI 轮次重新抽样时保留已核对样本，其余名额重新随机抽取。

页面可在「问题处理 → 归类评估」运行真实对照。它使用当前数据集和当前账号在浏览器保存的模型配置，最多抽 20 条人工已评估评论。需要查看、运行分析和处理问题权限。测评结果只在页面展示，已有评论归类、评估和报告不受影响。

从 `go-backend` 目录运行下列命令前，在当前环境配置 `WORKFLOW_COMPARE_DSN`（可读取目标数据集的 MySQL 连接）、`WORKFLOW_COMPARE_DATASET_ID`、`WORKFLOW_COMPARE_BASE_URL`、`WORKFLOW_COMPARE_MODEL` 和 `WORKFLOW_COMPARE_API_KEY`。

```sh
go test ./internal/api -run '^TestWorkflowClassificationComparison$' -count=1 -v
```

对照从人工评估记录抽取最多 100 条评论作为共同测试集，并从参考样例排除它们及正文相同的样例。两组使用相同模型和批量大小，对比耗时、调用次数、模型返回的 Token 用量和人工标签命中率。对照只读数据，仍会产生模型 API 用量。

Worker 已接入模型批量请求和单条兜底，按未分析评论恢复进度、事务写回成功结果，并在结束时清除加密凭据；暂停、取消、重置和数据集删除也会阻止旧 Worker 写回。同一分析任务由 Redis 持有者锁互斥，锁定期自动续租且仅持有者可释放，评论写回仍以数据库条件更新保证幂等。API 启动时会清理已结束任务的密文，并重新投递仍有密文的待处理或运行中任务，处理数据库提交后进程退出导致的漏投递。

抓取由独立 Scheduler 定时投递到 Asynq 的 `feed` 队列，Worker 处理抓取；手动抓取同步返回结果。抓取使用 Redis 数据集锁防止多实例和手动抓取重叠，长批次会续租；`FEED_MAX_ITEMS` 默认 2000，`ALLOW_PRIVATE_FEED_URL=0` 可启用严格 URL 检查。抓取入库与 AI 分析写回后会按原规则计算负面率、敏感关键词、评论量告警和 Z-score 异常，并发布 `alert:new` 事件。评论重放使用独立的个人快照与模拟告警，不混入正式评论流或告警事件。
