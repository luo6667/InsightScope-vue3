<div align="center">

# 📡 舆情雷达 InsightScope

**用户反馈分析与问题处置平台**

把多批用户评论变成可追溯的「**导入 → 归类 → 处置 → 报告**」工作链。

[![TypeScript](https://img.shields.io/badge/TypeScript-5.7-3178C6?logo=typescript&logoColor=white)](https://www.typescriptlang.org)
[![Vue](https://img.shields.io/badge/Vue-3-4FC08D?logo=vuedotjs&logoColor=white)](https://vuejs.org)
[![Vite](https://img.shields.io/badge/Vite-8-646CFF?logo=vite&logoColor=white)](https://vite.dev)
[![Tailwind CSS](https://img.shields.io/badge/Tailwind%20CSS-4-06B6D4?logo=tailwindcss&logoColor=white)](https://tailwindcss.com)
[![Go](https://img.shields.io/badge/Go-Gin-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![MySQL](https://img.shields.io/badge/MySQL-GORM-4479A1?logo=mysql&logoColor=white)](https://gorm.io)
[![Redis](https://img.shields.io/badge/Redis-Asynq-DC382D?logo=redis&logoColor=white)](https://redis.io)
[![Socket.io](https://img.shields.io/badge/Socket.io-实时-010101?logo=socket.io&logoColor=white)](https://socket.io)
[![ECharts](https://img.shields.io/badge/ECharts-5-AA344D?logo=apacheecharts&logoColor=white)](https://echarts.apache.org)

</div>

---

## 💡 这是什么？

InsightScope 面向需要持续处理用户反馈的产品团队。可以把不同日期的 CSV 评论追加到同一个产品，按来源 ID 或内容去重，自动整理相似问题，再由人核对、调整分类并记录处理进度。问题报告保存生成时的指标和原始评论引用。

### 作品集演示

演示案例模拟虚构商城的售后团队，从导入新一批评论，到定位配送或退款问题、核对原文、发布处置 Wiki。案例预置了已归类反馈、处理记录、Wiki、人工核对样本和一条疑似复发告警。

项目的关键设计包括**跨批去重与续跑**、**防止旧任务结果覆盖当前状态**、**用独立留出样本对照 AI 归类**。可从[三分钟演示路线与启动说明](docs/yanshi/portfolio-demo.md)开始，也可查看[导入与任务状态图](docs/yanshi/portfolio-architecture.md)和[已分好类的合成 CSV](docs/yanshi/data/)。预置判断只用于现场操作，真实模型效果见[单独的对照记录](docs/yanshi/portfolio-comparison.md)。

- 📥 **持续导入**：保留来源 ID、原文链接和评论时间；每批显示新增、重复跳过、无效行及错误原因。
- 🗂 **问题卡片**：按主题、关键词规则和文本相似度整理候选问题；可手动移入或移出评论。
- ✅ **多人处置**：个人账号、负责人、截止时间、逾期提示和带操作者的历史记录。
- 📊 **质量与复发**：人工标注归类样本，展示准确率和漏归类；解决后新反馈可触发疑似复发。
- 📝 **证据闭环**：告警直达触发评论与关联问题；处理报告记录指标快照，并链接评论和外部原文。
- 🧠 **可选 AI**：配置模型后，可一键分析并归类评论、生成报告，也可预览语义聚类，或在问题详情生成研判草稿。规则归类和固定格式处理报告仍可独立使用。

原有 3 个预标注场景在界面中标为“演示数据”。另提供明确标为“合成演示数据”的 1500 条售后案例；真实中文评论案例需按数据来源说明自行下载。

真实数据可在 `go-backend` 目录运行 `python scripts/prepare_public_case.py` 生成 `.local/public-case-sample.csv`，再通过「数据 → 导入」映射字段并异步导入。默认样本混合多个商品，适合验证导入与人工质检流程；展示单商品问题处理时请使用自己的单商品 CSV，或按 [后端说明](go-backend/README.md) 准备单商品样本。

电脑和手机都从「数据」进入。使用页首选择器切换数据集，在「概览」查看评论总量、分析进度和最近导入或抓取记录，也可以查看评论、导出 CSV。在「导入」上传文件，通过右上角「导入记录」查看批次，在「评论」检索原文。可复制当前 URL 分享指定数据集和标签，例如 `/data?tab=comments&dataset=7&comment=10`。原有 `/datasets`、`/import`、`/comments` 链接会跳转到相应标签，并保留原查询参数和锚点。

## 反馈处理流程

1. 管理员创建个人账号。在「数据 → 导入」上传 CSV，映射字段并预检；推荐同时提供稳定的来源 ID、原文链接和评论时间。确认后异步导入，最多 5 万行。
2. 查看批次记录中的新增、重复和无效行。相同来源 ID 的评论不会重复入库；没有来源 ID 时按内容、作者和平台去重。CSV 导入完成后，可在结果区启动一键自动分析或全量重新分析并查看进度。
3. 在「问题处理」核对自动整理的卡片，把误归类的评论移出，或新建卡片手动归类；分配负责人、截止时间和处理备注。实际修复生效后由处理人填写生效时间。
4. 在「问题处理 → 归类评估」抽样人工标注，查看准确率、漏归类率和误判。“已解决”为人工处理状态，不代表已验证修复效果。仅标记解决后新入库、实际发生在修复生效后且关联到该问题的负面评论触发待核查提醒；人工决定重新处理或填写依据排除。
5. 从告警进入触发评论与对应问题。在「舆情报告 → 处理报告」生成处置快照，或在「AI 周报」生成周期综述。

「问题处理」左侧显示可搜索和筛选的卡片，右侧默认显示当前问题的关联反馈和处理记录。需要修改时点「编辑」。管理员可在详情中点击「编辑」右边的「删除卡片」并确认。「批量 AI」提供一键自动分析和语义聚类与工单，研判与 Wiki 草稿从当前问题的详情进入。顶部任务状态可展开进度、控制和结果。旧 `/analysis?dataset=7` 链接会展开对应数据集的任务区。

AI 分维度情感在新分析的评论上记录产品质量与稳定性、功能与性能、界面与易用性、价格与促销、客服与售后、物流与交付六个方面。比如「商品质量好但送得慢」可分别记为质量正面、物流负面。评论详情展示 AI 标注，监控台按维度汇总正面、中性、负面和褒贬并存。未提及的方面不计数，既有已分析评论仍显示原总体情感，不自动回填。新增字段需要随部署运行数据库迁移。

「问题处理」默认显示「问题卡片」。一键自动分析完成后，可从任务区直接打开「归类评估」。旧 `/quality?dataset=7` 链接仍可打开对应数据集的评估标签。

选中有评论的问题后，可生成「AI 研判草稿」，核对引用、修改建议，再追加到处理备注并手动保存。查看[售后案例演示路线和真实样本核对步骤](go-backend/demo-data/after-sales/README.md)。

桌面可直接访问问题处理、知识 Wiki、数据、监控台、舆情报告、告警中心和设置，管理员另有成员管理入口。手机底栏直达问题处理、知识 Wiki、数据和监控台，其他页面收在「更多」。原有好评评论可以在「数据 → 评论」中查看。

## 问题知识 Wiki

把一次反馈处置沉淀成团队可搜索、可复用的知识页。一次演示可以按下面这条路径完成。

**问题处理 → 标记已解决 → 生成 Wiki 草稿 → 审核并发布 → 搜索知识页与查看复发记录**

1. 在「设置」配置自己的模型。选一张合成演示卡片，在「问题处理」保存处理备注并标为已解决。确认生成草稿，也可稍后点击卡片顶部操作栏的「生成 Wiki 草稿」。
2. 打开审核页，对照来源卡片核对症状、根因和标准回复。修改内容时预览会同步更新，保存后点击「发布知识页」。生成失败时可重试或手动补写草稿。
3. 「知识 Wiki」沿用工作区当前选中的数据集，也可在右上角切换。选择数据集后，列表依次展示已发布、待审核和已归档的知识页，可按关键词、标签、模块或状态筛选。详情页提供来源卡片、反馈量、同版本或同模块的相关页，以及新增疑似复发记录。达到提示阈值时，顶部横幅可回到来源卡片。

在「设置 → AI 服务」填写服务支持的向量模型 ID 后，Wiki 的「全部」和「已发布」列表可用「语义搜索」，候选范围为已发布页。管理者可在知识页的「相关知识页」中匹配同数据集的历史问题，并确认复发关联。匹配使用现有 BYOK 服务，每次取最近更新的至多 100 个候选，仅发送查询与经脱敏截短的标题和症状。确认关联沿用 Wiki 互链，不增加复发反馈计数。

本机也可以使用 `BAAI/bge-small-zh-v1.5`。将 ONNX 权重 `verified-model.onnx`、`tokenizer.json` 和用于推理的 `deps` 目录放在 `go-backend/.local/semantic-demo`，或通过 `-ModelDirectory` 指定模型目录。以下命令在 `go-backend` 下运行。用 `-Python` 指定与依赖版本匹配的解释器。

```powershell
.\start-wiki-embeddings.ps1 -Python 'D:/python/python.exe'
.\start.ps1
```

首次启动会记录本地解释器和模型位置，后续 `start.ps1` 自动启动或复用该服务。如 API 已运行，按现有后端启动流程重启以读取此设置。Go 只在启用时调用本机 `127.0.0.1:18765` 的固定向量端口。Wiki 页会自动使用本地向量，AI 服务中的对话与 Wiki 草稿仍用原有 BYOK 配置。

有问题处理权限的成员可在「问题处理 → AI → 语义聚类与工单」预览当前数据集最近 100 条已分析、未归类的负面评论分组。此入口复用同一向量配置。每组至少两条评论，可打开原评论、修改工单标题，再确认整组关联。系统复用同名卡片或新建待研判卡片。确认前若其中一条已被归类，整组写入会被拒绝，重新聚类即可看到最新候选。

如果保留了本地 BGE 配置，也可以在启动后端前将 `WIKI_LOCAL_EMBEDDINGS` 显式设为 `0`，使三个语义功能使用设置页的外部向量模型。使用蚂蚁数科时，API Base URL 填 `https://maas-api.antdigital.com/v1`，向量模型填 `text-embedding-v4`，API Key 需要有该模型的调用权限。蚂蚁数科网关实测支持每批最多 10 条，服务端按此分批。v4 的搜索、复发匹配和聚类阈值分别为 0.56、0.80 和 0.68，按合成演示样本校准。外部服务额度耗尽时，可取消显式覆盖并重启后端，恢复原有本地配置。向量按请求计算，切换后直接从原文本重新计算。已保存的工单和 Wiki 关联保留。

处理报告保留生成时的证据与指标快照。Wiki 知识页经过审核后发布，保留可编辑的处理知识和持续更新的复发时间线。

截图预留｜桌面审核页的表单和实时预览、详情页的疑似复发横幅。真实模型草稿质量的验收方法见[阶段 B 验证记录](docs/wiki-stage-b-verification.md)。

## ✨ 特性

- 📥 **CSV 批次导入** — 同一产品持续追加、跨批去重、来源字段和逐行错误记录
- 🗂 **问题处理** — 自动候选分组、人工调整、状态与优先级、备注历史
- 🔗 **告警与报告证据** — 告警定位触发评论，报告保存评论引用和外部原文链接
- 📌 **舆情报告** — 两类报告均可查看历史和导出 Markdown，浏览器旧周报在首次打开报告页时迁入服务端
- 🎬 **评论重放** — 按账号独立播放、暂停、继续与重播；切页和刷新恢复本轮统计，模拟告警不影响正式告警
- ⚙️ **批量分析队列** — 并发限流、断点续跑、失败重试，WebSocket 实时推送进度，可暂停 / 恢复 / 取消
- 🚨 **智能告警** — 负面率阈值 / 评论量（最近 N 分钟新增条数 ≥ 阈值，窗口 1~1440 分钟可配）/ 敏感关键词规则 + 滑动窗口 **Z-score 异常检测** + 60s 冷却防抖
- 🖥 **可视化大盘** — 情感环形图 · 按天趋势 · 热门主题 · 关键词云四图联动
- 🔒 **安全设计** — 个人账号使用服务端会话；用户自行填写 AI API Key 与模型，未完成分析任务的密钥经服务端加密暂存 MySQL，任务结束即删除
- 🧩 **演示模式** — 默认关闭，在设置开启后可导入内置场景并重放评论

## 🛠 技术栈

| 层 | 技术 |
|---|---|
| 前端 | Vue 3 (Composition API) · Vite · TypeScript · Tailwind CSS 4 · Pinia · TanStack Vue Query · Element Plus · ECharts（词云）· motion-v · socket.io-client |
| 后端 | Go · Gin · GORM · MySQL · Redis · Asynq · Socket.IO |
| AI | OpenAI 兼容 `/chat/completions`（OpenAI / DeepSeek）· SSE 流式输出 |

## 🚀 快速开始

> 依赖：Go、Node.js（仅用于 Vue/Vite）、MySQL 和 Redis。Go 后端沿用现有 `plfx` 数据库；迁移前先备份数据库。详细配置见 [Go 后端运行说明](go-backend/README.md)。

```powershell
# 在 go-backend 目录，启动 MySQL 和 Redis 后一键启动 Go 后端
.\start.cmd

# 首次运行：在 go-backend 目录交互创建管理员
go run ./cmd/create-admin

# 在 web 目录运行：
npm install
npm run dev
```

后端启动脚本首次运行会生成并保存本地加密密钥，自动执行增量迁移并启动 API、Worker、Scheduler；停止时在 `go-backend` 目录运行 `.\stop.cmd`。详细说明见 [Go 后端运行说明](go-backend/README.md)。

> 前端是纯 SPA（Vue 3 + Vite），`/api` 的转发只在开发期由 Vite 代理完成（见 `web/vite.config.ts` 的 `server.proxy`，
> 目标地址取 `web/.env` 里的 `API_TARGET`，默认 `http://localhost:5176`）。

打开 `http://localhost:3000` 并登录 →「数据 → 导入」预检并上传 CSV →「问题处理」核对和记录处置 →「问题处理 → 归类评估」人工标注 →「舆情报告」生成可追溯报告。问题处理流程无需 Docker 或 AI Key。

## 🚀 生产部署（nginx 反代）

前端静态产物由 nginx 托管；Go API 提供 REST、Socket.IO 与 SSE；Worker 和 Scheduler 作为后台进程运行。MySQL、Redis 和加密主密钥是后端必需配置。

```bash
# 1. 构建前端（产物是纯静态文件，落在 web/dist/，交给 nginx 托管）
cd web && npm run build

# 2. 构建后端（在 go-backend 目录）
go build -o insight-api ./cmd/api
go build -o insight-worker ./cmd/worker
go build -o insight-scheduler ./cmd/scheduler
```

前端环境变量（构建时注入，写在 `web/.env`）：`VITE_API_BASE=/api`、`VITE_SOCKET_URL=`（同源走 nginx，留空）。
访问控制由 Go 后端的个人会话负责，浏览器只持有 HttpOnly 会话 Cookie。

nginx 示例（前端静态文件 + API 和 Socket.IO 转发到 Go API）：

```nginx
server {
  listen 80;
  server_name your-domain.com;

  # Vue 3 SPA 静态产物（history 路由需回退到 index.html）
  root /var/www/insightscope;      # 指向 web/dist
  index index.html;
  location / { try_files $uri $uri/ /index.html; }

  # Go API（含 /api/ai 的 SSE 流式转发）
  location /api/ {
    proxy_pass http://127.0.0.1:5176;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_buffering off;           # AI 分析 / 周报是流式输出，必须关闭缓冲
    proxy_read_timeout 300s;
  }

  # socket.io（WebSocket 需要 Upgrade 头）
  location /socket.io/ {
    proxy_pass http://127.0.0.1:5176;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header Host $host;
  }
}
```

> Go API 校验登录会话；前端登录页只负责交互，不承担权限判定。

## 🧭 三分钟演示

1. 在「数据 → 导入」上传 CSV，创建产品反馈数据集。
2. 再次上传到同一产品，查看跨批去重和无效行记录。
3. 在「问题处理」的「AI」菜单启动自动分析，或手动核对归类、设置优先级和状态并留下备注。
4. 在「舆情报告 → 处理报告」生成报告，查看指标快照和可点击的原始评论引用。

在「设置」开启「演示模式」后，可在「数据 → 导入」创建内置场景，在「监控台」播放、暂停和重播评论。演示模式默认关闭，开关状态保存在当前浏览器。

## 📁 目录结构

```
├── go-backend/           # Gin API + GORM + MySQL + Redis/Asynq
│   ├── cmd/              # api / worker / scheduler / migrate 入口
│   └── internal/         # 业务接口、分析、告警、实时事件和迁移
└── web/                  # Vue 3 + Vite + Tailwind CSS 4 单页应用
    └── src/
        ├── router/       # vue-router 路由表
        ├── layouts/      # SiteLayout（悬浮岛导航）/ IslandItem
        ├── views/        # 各页面组件（问题处理 / 监控台 / 导入 / 报告 / 告警 / 分析 / 设置）
        ├── components/   # 公共组件（ui 设计系统 / EChart 封装 / dashboard 子组件 / 弹窗）
        ├── composables/  # useData（TanStack Vue Query）/ useDatasetSocket / useTheme 等
        ├── api/          # axios 封装与 API 层
        ├── stores/       # Pinia 状态（workspace / AI 设置，localStorage 持久化）
        └── lib/          # AI 流式调用 / echarts / 校验 / 工具
```
