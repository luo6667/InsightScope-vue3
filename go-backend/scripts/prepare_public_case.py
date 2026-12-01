"""Export attributed, real Chinese product reviews to an InsightScope CSV.

The default mode downloads a bounded mixed-product sample from the official
Hugging Face dataset viewer API. --single-product downloads the full training
split with the optional datasets package and selects one product.
"""

from __future__ import annotations

import argparse
import csv
import json
import os
import time
from collections import Counter, defaultdict
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import urlencode
from urllib.request import urlopen


SOURCE = "OpenModels/Chinese-Herbal-Medicine-Sentiment"
SOURCE_URL = f"https://huggingface.co/datasets/{SOURCE}"
ROWS_API = "https://datasets-server.huggingface.co/rows"
SENTIMENT = {"positive": "pos", "negative": "neg", "neutral": "neu"}
OUTPUT_DIR = Path(".local")
os.environ.setdefault("HF_HOME", str((OUTPUT_DIR / "hf-cache").resolve()))


def save(rows: list[dict], path: Path, mode: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", encoding="utf-8-sig", newline="") as file:
        writer = csv.writer(file)
        writer.writerow(["content", "author", "platform", "sentiment", "sourceId", "sourceUrl", "timestamp"])
        for item in rows:
            row = item["row"]
            writer.writerow([
                row["review_text"], row.get("username") or "匿名用户", "公开中文商品评论",
                SENTIMENT[str(row.get("sentiment_label", "")).lower()],
                f"{row['product_id']}-{item['row_idx']}",
                f"{ROWS_API}?{urlencode({'dataset': SOURCE, 'config': 'default', 'split': 'train', 'offset': item['row_idx'], 'length': 1})}",
                row["review_time"],
            ])
    labels = Counter(item["row"]["sentiment_label"] for item in rows)
    manifest = {
        "source": SOURCE_URL,
        "split": "train",
        "mode": mode,
        "rowCount": len(rows),
        "productCount": len({item["row"]["product_id"] for item in rows}),
        "sentimentCounts": labels,
        "generatedAt": datetime.now(timezone.utc).isoformat(),
        "note": "真实公开评论的原有情感标签来自平台好评/中评/差评分类；不代表本项目模型准确率",
    }
    path.with_suffix(".json").write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"已导出 {len(rows)} 条真实评论、{manifest['productCount']} 个商品：{path}")
    print(f"来源：{SOURCE_URL}")


def page(offset: int, length: int = 100) -> dict:
    query = urlencode({"dataset": SOURCE, "config": "default", "split": "train", "offset": offset, "length": length})
    for attempt in range(3):
        try:
            with urlopen(f"{ROWS_API}?{query}", timeout=30) as response:
                return json.load(response)
        except Exception:
            if attempt == 2:
                raise
            time.sleep(attempt + 1)
    raise RuntimeError("无法读取公开数据接口")


def sample(limit: int) -> None:
    rows = []
    offset = 0
    while len(rows) < limit:
        result = page(offset)
        batch = result.get("rows", [])
        if not batch:
            break
        for item in batch:
            row = item["row"]
            if row.get("review_text") and row.get("review_time") and row.get("product_id") and str(row.get("sentiment_label", "")).lower() in SENTIMENT:
                rows.append(item)
                if len(rows) == limit:
                    break
        offset += len(batch)
    if len(rows) < limit:
        raise RuntimeError(f"公开接口只返回 {len(rows)} 条有效评论，未达到要求的 {limit} 条")
    save(rows, OUTPUT_DIR / "public-case-sample.csv", "mixed-product-sample")


def single_product() -> None:
    try:
        from datasets import load_dataset
    except ImportError as error:
        raise SystemExit("单商品模式需要先安装 datasets：python -m pip install datasets") from error
    groups = defaultdict(list)
    for index, row in enumerate(load_dataset(SOURCE, split="train")):
        if row.get("review_text") and row.get("review_time") and row.get("product_id") and str(row.get("sentiment_label", "")).lower() in SENTIMENT:
            groups[str(row["product_id"])].append({"row_idx": index, "row": row})
    candidates = []
    for product_id, reviews in groups.items():
        labels = Counter(str(item["row"]["sentiment_label"]).lower() for item in reviews)
        if len(reviews) >= 500 and labels["negative"] >= 40:
            candidates.append((len(reviews), product_id))
    if not candidates:
        raise RuntimeError("没有找到至少 500 条评论且至少 40 条负面评论的商品")
    _, product_id = max(candidates)
    reviews = sorted(groups[product_id], key=lambda item: (item["row"]["review_time"], str(item["row"].get("user_id", ""))))[:2000]
    save(reviews, OUTPUT_DIR / "public-case-single-product.csv", "single-product")
    print(f"商品 ID：{product_id}")


def single_from_sample() -> None:
    """Extract one product from the bounded public sample without claiming completeness."""
    path = OUTPUT_DIR / "public-case-sample.csv"
    if not path.exists():
        raise SystemExit("请先运行默认模式下载多商品样本")
    with path.open(encoding="utf-8-sig", newline="") as source:
        reader = csv.DictReader(source)
        fields = reader.fieldnames
        groups = defaultdict(list)
        for row in reader:
            groups[row["sourceId"].rsplit("-", 1)[0]].append(row)
    if not groups:
        raise SystemExit("样本没有可用商品")
    product, rows = max(groups.items(), key=lambda item: (len(item[1]), item[0]))
    rows.sort(key=lambda row: (row["timestamp"], row["sourceId"]))
    if len(rows) < 2:
        raise SystemExit("单商品评论不足以拆分两批")
    split = len(rows) // 2
    for number, batch in enumerate((rows[:split], rows[split:]), 1):
        with (OUTPUT_DIR / f"public-case-single-sample-{number}.csv").open("w", encoding="utf-8-sig", newline="") as output:
            writer = csv.DictWriter(output, fieldnames=fields)
            writer.writeheader()
            writer.writerows(batch)
    manifest = {"source": SOURCE_URL, "license": "MIT (数据集声明)", "mode": "bounded-sample-single-product",
                "productId": product, "rowCount": len(rows), "firstTime": rows[0]["timestamp"], "lastTime": rows[-1]["timestamp"],
                "batchCounts": [split, len(rows) - split], "note": "从 1500 条多商品样本筛选，非该商品完整评论；仅验证导入，不证明归类效果或真实修复成效。"}
    (OUTPUT_DIR / "public-case-single-sample.json").write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(manifest, ensure_ascii=False))


def main() -> None:
    parser = argparse.ArgumentParser(description="导出真实中文商品评论为 InsightScope CSV")
    parser.add_argument("--rows", type=int, default=1500, help="多商品样本条数，默认 1500")
    parser.add_argument("--single-product", action="store_true", help="下载完整数据集并选取一个商品（需要 datasets）")
    parser.add_argument("--single-from-sample", action="store_true", help="从已有有限样本中选取单商品，生成按时间拆分的两批 CSV")
    args = parser.parse_args()
    if args.single_from_sample:
        single_from_sample()
    elif args.single_product:
        single_product()
    elif not 1 <= args.rows <= 5000:
        parser.error("--rows 必须在 1–5000 之间")
    else:
        sample(args.rows)


if __name__ == "__main__":
    main()
