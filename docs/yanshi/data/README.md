# 虚构商城作品集案例

这是合成演示数据，包含 13 条参考评论和 25 条后到评论。配送超时、退款到账慢、优惠券无法使用各有问题卡片和已发布 Wiki，另有好评和暂不归类两类测试标签。

- [reference.csv](reference.csv) 记录 Wiki 发布前的评论，可重复上传演示跨批去重。
- [holdout.csv](holdout.csv) 记录发布后的留出评论，每个类别 5 条不同原文。
- [corpus.json](corpus.json) 是两份 CSV 和种子案例的共同来源。预置的评估判断用于演示页面操作，真实模型实测单独记录。

在 `go-backend` 运行 `go run ./cmd/seed-demo -portfolio` 只生成 CSV，追加 `-seed` 会同时创建完整演示数据集。命令保留已存在的同名案例和处理记录。使用独立演示库的步骤、三分钟台词和实测结果见[演示说明](../portfolio-demo.md)。
