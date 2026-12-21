# InsightScope 三分钟作品集演示

## 准备

需要 MySQL、Redis、Go 和 Node.js。使用现有 MySQL 账号创建演示专库。

```sql
CREATE DATABASE IF NOT EXISTS plfx_demo CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
```

启动 MySQL 和 Redis。在 `go-backend` 目录开启 PowerShell。如果机器上已经运行另一个实例，为独立演示分配空闲 API 端口，并把前端 `API_TARGET` 指向同一端口。

```powershell
$env:MYSQL_DATABASE = 'plfx_demo'
go run ./cmd/migrate -bootstrap-demo
go run ./cmd/seed-demo -portfolio -seed
go run ./cmd/create-admin
.\start.ps1
```

已有演示管理员时跳过创建账号。另开终端，在 `web` 运行 `npm ci` 和 `npm run dev`。打开 `http://localhost:3000` 登录，选择 **虚构商城｜作品集演示（合成）**。种子命令会打印数据集 ID，重复执行时复用同名案例。

离线演示可以看评论、处置记录、Wiki、告警和预置评估，并生成固定格式处理报告。现场生成 AI 草稿或运行真实对照需要提前配置模型和 BYOK 密钥。

## 三分钟讲稿

| 时间 | 操作 | 台词 |
|---|---|---|
| 0:00–0:35 | 数据 → 概览，查看两批导入历史 | 产品团队按批次收到反馈。来源 ID 随评论保留，重复导入会跳过。Worker 分批提交评论和进度，失败可以从已提交位置继续。 |
| 0:35–1:15 | 问题处理 → 配送超时，打开反馈、备注和复发证据 | 同类反馈归到一张卡片。超过修复生效时间的新反馈可以触发疑似复发核查，处理人能回到具体原文。 |
| 1:15–1:55 | 知识 Wiki → 配送超时 → 核对关联反馈 | Wiki 既保存结构化内容，也保存服务端渲染的 Markdown。核对只更新人工答案。每条反馈的核对进度和对照可用的不同原文分开展示。 |
| 1:55–2:30 | 归类评估与[实际对照报告](portfolio-comparison.md) | 25 条测试评论在 Wiki 发布后进入，两组使用同一批评论和同一个模型。我会同时看正确数、参考覆盖、调用成本和错例。 |
| 2:30–3:00 | 舆情报告 → 生成处理报告并点开引用 | 报告保存当时的指标快照和反馈引用。后续可以沿报告、卡片找到原文并复核。 |

## 演示备选操作

- 新建一个导入数据集，将 [reference.csv](data/reference.csv) 导入两次，保留 `sourceId` 映射，展示先新增、再跨批去重。CSV 的 `goldLabel` 用于核对，导入时可忽略。
- 选择退款到账慢、优惠券无法使用查看另外两篇 Wiki。需要演示新 Wiki 时，单独建一张演示卡片、关联反馈，再结案生成草稿。
- 告警中心已有一条配送疑似复发的合成证据，可点回关联反馈。

[两张架构图](portfolio-architecture.md)可以配合讲稿打开。
