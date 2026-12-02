# Go 后端迁移验证记录

单商品有限样本：运行 `python scripts/prepare_public_case.py --single-from-sample`，从已有的 1,500 条公开样本筛出商品 `6097668` 的 26 条评论，时间为 2018-06-11 至 2024-06-03，按时间拆成 13 条和 13 条，文件及来源清单保存在 `.local`。这不是该商品全部评论，不能据此推断归类准确率或真实修复效果；两批导入和重试尚需在隔离数据库验证。

2026-12-01：检查了两批 CSV 的行数、商品 ID、来源 ID 唯一性、时间顺序和数据集 API 来源链接，均符合预期。`go test ./...` 通过，但未设置隔离数据库连接，依赖 MySQL 的集成用例被跳过。尝试启动原有隔离 MySQL 时服务未监听，数据库导入与重试未验证；未连接业务库。

2026-12-01 后续验证：使用独立 MySQL 33307 的 `plfx_go_it` 和 Redis 16379，`TestFeedbackWorkflowMySQL`、`TestAccountAndProblemWorkflowMySQL`、`TestAsyncImportWorkflowMySQL` 均通过。新增 `TestPublicSingleProductSampleImport` 将上述 13+13 条真实样本导入独立测试集，重复导入第二批跳过 13 条，核对 26 条来源链接，测试完成后删除测试集。该测试使用快速批量导入接口，异步预检、重试及浏览器流程没有使用这批真实样本验证。

验证日期：2026-11-21。写入式功能测试在独立的 `plfx_go_it` 测试库（端口 13306）和 Redis 测试实例（端口 16379）运行。测试库由原 Node Sequelize 模型建表，再执行 Go 的版本化迁移。原 `plfx` 数据库先备份，再执行只新增表的迁移与只读 API 核对。没有使用 Docker。

| 检查 | 结果 |
| --- | --- |
| 原 Node 后端 | Vitest 4 个文件、66 项通过 |
| Vue 前端 | `npm run build` 通过（Vite 有单个大于 500 KB 的 bundle 提示） |
| Go 后端 | `go test ./...`、`go vet ./...` 通过 |
| 原表结构契约 | 导入、评论 JSON 字段、编辑、统计缓存失效、Redis 故障回退、抓取去重、告警、分析写回、重置通过 |
| 实际进程联调 | Go API 的 `/healthz`、`/readyz`、鉴权状态、场景列表通过；API → Asynq → Worker → MySQL 的定时抓取通过 |
| 实时联调 | Node `socket.io-client 4.x` 连接 Go API，在另一 Go API 实例触发模拟后收到 `comment:stream`；Redis 重启后再次通过 |
| 浏览器渲染 | Headless Chrome 经 Vite → Go API 打开数据集、评论、监控台、分析、报告、告警、设置 7 个页面，均渲染；前 6 个显示隔离测试数据集 |
| Redis 中断 | 统计查询回退 MySQL；`/readyz` 和新分析任务返回 503；恢复后跨实例实时事件恢复 |
| 队列数据丢失 | 自动补投使用 MySQL 未完成任务和固定 Asynq 任务 ID；测试覆盖队列项丢失后恢复、重复扫描不产生重复任务 |
| Worker 中断续跑 | 隔离 MySQL 中 16 条评论，首批 8 条写回后取消 Worker 上下文；新 Worker 完成剩余 8 条，任务变为 `done`，临时密钥清除 |
| 浏览器交互 | Chrome 经 Vite → Go API 完成粘贴导入 3 条、监控台模拟流入、评论情感与主题修正、搜索筛选、告警规则新增与停用、数据集删除 |
| AI 设置 | 浏览器填写假的测试 Key 与模型并保存；`insight-ai-settings` localStorage 写入，刷新页面后两个字段恢复 |
| Windows 一键启动 | Windows PowerShell 5.1 下运行 `start.cmd`，自动生成并复用 32 字节加密密钥、编译、迁移、启动 API/Worker/Scheduler；重复启动不创建新进程；`stop.cmd` 后再次启动成功，`/readyz` 正常，原库 4 个数据集可读，`localhost:3000` 来源的 Socket.IO 客户端连接成功 |

## 原数据库迁移与对照

迁移前使用 `mysqldump --single-transaction` 备份到 Git 忽略的 `.backups/plfx-2026-11-21-before-go.sql`（329,613 字节；SHA-256 `4131F9116D9BE0DA9EF4EACB3B4E6360C5B2587A6C85172332C9EAF1710FB474`）。该文件包含用户数据，不应提交。迁移前后原表的精确行数与最大 ID 完全一致：

| 表 | 行数 | 最大 ID |
| --- | ---: | ---: |
| datasets | 4 | 28 |
| comments | 1,332 | 4,805 |
| analysis_jobs | 5 | 23 |
| alerts | 16 | 49 |
| alert_rules | 4 | 51 |

迁移新增 `schema_migrations`、`analysis_job_secrets`、`dataset_versions`；旧表没有重建。Go API 在独立端口连接原库时，`/healthz`、`/readyz` 正常，返回 4 个数据集；抽查数据集 5 的评论分页与统计均为 420 条。

## 1 万条评论负载测试

环境：Windows/amd64、16 个逻辑 CPU、Go 1.27.1、MySQL 8.0.44、Redis 8.10.3。单数据集 10,000 条未分析评论，另有一个 100 条评论数据集；模型为本地模拟 HTTP 服务，无真实模型费用。测试命令为设置隔离测试库的 `GO_INTEGRATION_DSN`、`GO_INTEGRATION_REDIS` 和 `GO_LOAD_TEST=1` 后运行 `go test ./internal/api -run TestTenThousandCommentsAndBackgroundAnalysis -count=1 -timeout=8m -v`。

| 操作 | 结果 |
| --- | ---: |
| 插入 10,000 + 100 条 | 601 ms |
| 第 3 页、每页 50 条，按情感筛选 | 30 ms |
| 统计 | 57 ms |
| 导出 10,000 条 JSON | 413 ms |
| 后台分析 10,000 条 | 19.18 s，约 521 条/秒 |

以上是单机、模拟模型、隔离数据库的测量值；不代表用户模型的网络耗时或生产并发性能。负载测试会删除自己创建的数据集。

## 已发现并修复

- GORM `map` 更新 MySQL JSON 字段时把 `[]string` 当成 SQL 元组；改为显式 JSON 字符串，并用原表结构重测分析写回及重置。
- 原 `datasets.updatedAt` 只有秒级精度，无法安全地充当缓存版本；增量增加 `dataset_versions` 表，在评论变更事务中递增版本，并验证编辑后统计不命中旧缓存。
- Worker 续跑时，MySQL 对值没有变化的 `running` 状态更新返回影响 0 行，旧逻辑将其当成任务已停止；改为读取任务当前状态再决定是否退出，并用首批写回后中断的集成测试重测。

## 验证边界

- 浏览器已覆盖上述主要交互；CSV 上传、URL 抓取表单、真实模型生成报告等仍主要由接口测试覆盖，未做全部浏览器逐项点击。
- Worker 中断续跑使用受控上下文取消和本地模拟模型，未实际杀死操作系统进程或调用付费真实模型。Redis 队列丢失补投另有独立测试。

# 用户反馈处理流程验证（2026-11-30）

- `go test ./...`：Go 全套单元、接口、迁移及实时事件测试通过。
- `GO_INTEGRATION_DSN=root:...@tcp(127.0.0.1:33307)/plfx_go_it?parseTime=true&charset=utf8mb4 go test ./internal/api -run TestFeedbackWorkflowMySQL`：隔离 MySQL 8.0 实测跨批去重、无效行、自动归类、人工处置、分页、报告快照和告警依据。
- `npm run build`、`npm run lint`：前端生产构建、类型检查和 lint 通过。Chrome 实测两批 CSV 上传、问题卡片、评论分页和报告引用。
- Chrome 中写入一条旧版 `insight-reports` 历史后打开原周报页：MySQL 新增一条报告，页面历史显示该记录，localStorage 旧记录清空；重复保存由 `sourceKey` 去重。
- 本地完整流程在隔离 MySQL/Redis 中验证：一键启动 Go API/Worker/Scheduler → 导入两批 CSV → 核对问题卡片与处理记录 → 生成带来源链接的 MySQL 报告。未调用付费 AI。

## 账号、质检与大批量导入改造（2026-12-01）

- `go test ./...` 在允许本机回环端口的环境下通过；默认沙箱会阻止测试中的临时 Redis、Socket.IO 端口，导致 `EACCES`，与代码断言无关。
- `go vet ./...`、前端 `npm run build`（含 Vue 类型检查）和 `npm run lint` 通过。构建仍有 Dashboard 单个包大于 500 KB 的提示。
- CSV 解析测试覆盖带引号换行、无效行、重复列映射和 50,000 行上限；会话测试覆盖未登录、缺少 CSRF 及正常退出；合成案例测试核对解决前后时间窗口。
- `go run ./cmd/seed-demo` 已生成共 1,500 条的合成售后案例及前后两批 CSV。公开中文商品评论导出脚本的字段与数据集页面核对过，但本机尚未安装 Python `datasets`，未执行实际下载。
- 默认 MySQL（3306）和 Redis（6379）未运行。另以项目 `.local` 下的新数据目录启动隔离 MySQL 8.0（33307）和 Redis（16379），仅使用 `plfx_go_it` 测试库；没有连接或改写原业务库。
- `TestFeedbackWorkflowMySQL`、`TestAsyncImportWorkflowMySQL` 和 `TestAccountAndProblemWorkflowMySQL` 在隔离 MySQL 上通过。后两项分别核对异步任务分块、去重、无效行、自动归类、重复执行，以及真实 Cookie 会话、成员创建停用、问题指派、操作者历史和解决后趋势。
- `GO_LOAD_TEST=1` 的 50,000 行导入边界测试通过，用时约 74 秒：新增 49,998 条、跳过 1 条重复、记录 1 条无效行，自动归入 1 张问题卡片；重复执行没有产生重复评论。该耗时只反映本机隔离 MySQL、当前测试数据形态，不是生产性能承诺。
- 在另一套新建隔离 MySQL 中执行 `go run ./cmd/seed-demo -seed -out .local/qa-seed-output` 成功；数据库核对得到 `synthetic` 数据集 1 个、评论 1,500 条、问题卡片 4 张、疑似复发提示 1 条。测试实例和生成的临时数据已关闭并清理。
- 原单商品模式的全量下载在本机网络下没有进度；改用同一数据集的官方分页接口增加默认多商品样本模式。运行 `python scripts/prepare_public_case.py` 已生成 `.local/public-case-sample.csv`：1,500 条真实中文评论、229 个商品、1,500 个不重复来源 ID，原始情感分布为正面 1,132、负面 194、中性 174；CSV 加入逐行数据集 API 来源链接后约 519 KB，来源与标签分布记录在同名 JSON。该文件留在 Git 忽略的 `.local`，可随时重生成。单商品模式仍保留，但未在当前网络下验证。
- Chrome 实测管理员登录、成员创建、1,500 行 CSV 字段映射与预检（1,500 行有效）、异步导入（1,500 行完成）、问题卡片、人工标注、负责人指派与备注历史、无需 AI Key 的处理报告。报告展示负责人、处理记录与逐条公开数据来源。浏览器无控制台或 HTTP 错误；390 px 窄屏没有横向溢出。
- 自动问题卡片在真实样本上暴露了空评价和短好评误建卡问题；加入投诉线索门槛后，同一批 1,500 条评论产生 3 张候选卡片。相关卡片仍可能包含正面评论，需要人工核对；这份数据混合 229 个商品，不能据此得出单商品处理结论。人工标注仅试点 1 条，页面显示的准确率没有统计意义。合成数据的改善幅度仅是预设演示值；公开数据集原有的情感标签也不作为本项目模型效果评估的独立真值。

## 评论集权限（2026-12-01）

- 隔离 MySQL 8.0 测试库 `plfx_go_it` 执行迁移 025、026；旧业务库未连接。`TestAccountAndProblemWorkflowMySQL` 实测处理人员初始不可见、管理员授权后可处理和生成报告、撤权后 403、跨评论集告警不泄漏、未获导入权限时不能查询任务 ID。
- Go 全量 `go test ./... -count=1` 在隔离 MySQL（33307）和 Redis（16379）上通过；测试实例随后正常关闭。`go vet ./...` 通过。
- 前端 `npm run lint`、`npm run build`（含 Vue 类型检查）通过。成员授权矩阵在窄屏采用横向滚动，尚未进行浏览器截图复核。
## 问题列表与 AI 归类性能（2026-12-01）

- 隔离 MySQL 8.0，本机 10 张卡片、1,000 条评论、20 次循环：旧实现的计数查询平均 11.26 ms（每轮 20 次查询，不含卡片列表）；新列表接口整体平均 4.15 ms（每轮 2 次查询，含卡片列表）。两项测量范围不同，仅作本机参考，不代表生产性能。
- 同一隔离环境的后续测量：问题列表旧计数查询平均 9.79 ms，新完整接口平均 3.55 ms；20 条质检样本的旧逐条评论查询平均 6.51 ms，新完整接口平均 1.65 ms。前者均不含列表和计数查询，后者包含完整接口，测量范围不同。
- 前端生产构建：控制台主包由约 576.3 KB 变为 13.8 KB；图表单独约 563.5 KB，进入图表区仍需下载，实际首屏时间取决于网络和缓存。
- 本机 Chrome 无头模式、Vite 开发服务和模拟统计数据下，进入控制台到图表标题可见约 1.81 秒；未取得修改前同条件首屏数据，不能据此推断首屏加速幅度。
- Chrome 模拟 AI：20 条评论、每批 5 条、每批模拟 100 ms 延迟，4 次串行请求约 960 ms、0 次模拟失败。该结果不代表真实模型耗时或失败率；没有真实服务限流数据，保留串行调度。

## 删除历史前后趋势与新增反馈提醒（2026-12-02）

- 删除问题详情、新处理报告及服务端的前后 7 天趋势接口；保留历史报告快照和人工处理状态。实际修复时间用于区分新增反馈，不表示已经验证修复效果。
- `TestProblemRecurrenceMySQL` 先复现手动归入后缺少提醒，再验证四个归类入口、入库及发生时间边界、好评和未知情感排除、同证据去重、排除后新证据、证据移动和删除、类型合并不补发、重新解决、并发重复及事务回滚。排除时证据更新返回 409，不误排除新提醒。
- 在隔离 MySQL `127.0.0.1:33307/plfx_go_it` 和 Redis `127.0.0.1:16379` 执行 `go test ./... -count=1 -timeout=6m` 全部通过，无需新增数据库迁移。
- `npm run build`（含 Vue 类型检查）、`npm run lint` 通过；构建仍有原有的图表包超过 500 KB 提示。
- 现有 Chrome 自动化入口共 28 项回归通过；新增用例覆盖 1280px 和 390px、原评论入口、排除理由、人工重新处理、不请求旧趋势接口，并验证无横向溢出。补充截图和溢出断言后，单独重跑这两项通过；截图保存在忽略的 `web/test-results`。
