package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
)

const demoName = "虚构商城售后反馈（合成演示）"

type sample struct {
	ID        string
	Theme     string
	Content   string
	Sentiment string
	Timestamp time.Time
	CreatedAt time.Time
}

type themeSpec struct {
	key, beforeBad, beforeGood, afterBad, afterGood string
	beforeCount, afterCount                         int
	beforeNegative, afterNegative                   int
}

func examples() ([]sample, time.Time) {
	effective := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	specs := []themeSpec{
		{"支付与退款", "退款申请后迟迟不到账，售后进度太慢", "退款进度清楚，处理基本顺畅", "退款仍未及时到账，希望继续改进", "退款当天到账，处理速度很好", 300, 90, 252, 25},
		{"物流与配送", "物流信息更新慢，快递超过预计时间", "物流状态清晰，配送基本准时", "物流偶尔延迟，包裹比预计晚到", "物流更新及时，快递按时送达", 280, 80, 196, 20},
		{"客服与售后", "客服回复太慢，售后问题没有解决", "客服有回应，售后流程尚可", "客服再次长时间不回复，售后问题复发", "客服回复及时，售后体验不错", 160, 150, 104, 108},
		{"价格与促销", "优惠活动说明不清，价格结算有疑问", "优惠信息清楚，价格可以接受", "优惠规则偶尔不清晰", "优惠展示清楚，价格符合预期", 220, 220, 44, 35},
	}
	rows := make([]sample, 0, 1500)
	for themeIndex, spec := range specs {
		for phase := 0; phase < 2; phase++ {
			count, negative := spec.beforeCount, spec.beforeNegative
			bad, good := spec.beforeBad, spec.beforeGood
			start := effective.Add(-7 * 24 * time.Hour)
			if phase == 1 {
				count, negative = spec.afterCount, spec.afterNegative
				bad, good = spec.afterBad, spec.afterGood
				start = effective
			}
			for i := 0; i < count; i++ {
				position := (i*37 + themeIndex*11) % count
				text, sentiment := good, "pos"
				if position < negative {
					text, sentiment = bad, "neg"
				}
				timestamp := start.Add(time.Duration(i) * (7*24*time.Hour - time.Hour) / time.Duration(count))
				rows = append(rows, sample{ID: fmt.Sprintf("DEMO-%d-%d-%04d", themeIndex+1, phase+1, i+1), Theme: spec.key,
					Content: fmt.Sprintf("%s；订单场景 %02d。", text, i%40+1), Sentiment: sentiment,
					Timestamp: timestamp, CreatedAt: timestamp.Add(30 * time.Minute)})
			}
		}
	}
	return rows, effective
}

func writeFiles(directory string, rows []sample, effective time.Time) error {
	if err := os.MkdirAll(directory, 0755); err != nil {
		return err
	}
	for phase := 0; phase < 2; phase++ {
		name := "before.csv"
		if phase == 1 {
			name = "after.csv"
		}
		file, err := os.Create(filepath.Join(directory, name))
		if err != nil {
			return err
		}
		writer := csv.NewWriter(file)
		if err := writer.Write([]string{"content", "author", "platform", "sentiment", "sourceId", "timestamp"}); err != nil {
			file.Close()
			return err
		}
		for index, row := range rows {
			isAfter := !row.Timestamp.Before(effective)
			if isAfter != (phase == 1) {
				continue
			}
			record := []string{row.Content, fmt.Sprintf("演示用户%03d", index%300+1), "虚构商城", row.Sentiment, row.ID, row.Timestamp.Format(time.RFC3339)}
			if err := writer.Write(record); err != nil {
				file.Close()
				return err
			}
		}
		writer.Flush()
		if err := writer.Error(); err != nil {
			file.Close()
			return err
		}
		if err := file.Close(); err != nil {
			return err
		}
	}
	manifest := map[string]any{"label": "合成演示数据", "product": "虚构商城售后系统", "totalRows": len(rows),
		"effectiveAt": effective.Format(time.RFC3339),
		"note":        "评论、账号及处理时间线均为程序生成，仅用于功能演示；已解决为人工处理状态，不代表已验证修复效果"}
	encoded, _ := json.MarshalIndent(manifest, "", "  ")
	return os.WriteFile(filepath.Join(directory, "manifest.json"), append(encoded, '\n'), 0644)
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func seed(rows []sample, effective time.Time) error {
	db, err := demoDB()
	if err != nil {
		return err
	}
	if !db.Migrator().HasColumn("problem_cards", "effectiveAt") {
		return fmt.Errorf("请先运行 go run ./cmd/migrate")
	}
	return seedAfterSales(db, rows, effective)
}

func demoDB() (*gorm.DB, error) {
	dsn := (&mysqlDriver.Config{User: env("MYSQL_USER", "root"), Passwd: env("MYSQL_PASSWORD", "1234"), Net: "tcp",
		Addr: env("MYSQL_HOST", "127.0.0.1") + ":" + env("MYSQL_PORT", "3306"), DBName: env("MYSQL_DATABASE", "plfx"),
		ParseTime: true, Params: map[string]string{"charset": "utf8mb4"}}).FormatDSN()
	return gorm.Open(mysql.Open(dsn), &gorm.Config{})
}

func seedAfterSales(db *gorm.DB, rows []sample, effective time.Time) error {
	var existing int64
	if err := db.Model(&data.Dataset{}).Where("name = ? AND type = ?", demoName, "synthetic").Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return fmt.Errorf("合成案例已存在；为避免覆盖已有处理记录，本命令不会重复写入")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		dataset := data.Dataset{Name: demoName, Platform: "虚构商城", Type: "synthetic"}
		if err := tx.Create(&dataset).Error; err != nil {
			return err
		}
		datasetID := strconv.FormatUint(dataset.ID, 10)
		cards := map[string]*data.ProblemCard{}
		for _, key := range []string{"支付与退款", "物流与配送", "客服与售后", "价格与促销"} {
			card := &data.ProblemCard{DatasetID: datasetID, Title: key, GroupKey: key, Priority: "medium", Status: "resolved", Note: "演示：虚构售后流程调整于 2026-11-20 生效", ResolvedAt: &effective, EffectiveAt: &effective}
			if key == "价格与促销" {
				card.Status = "in_progress"
				card.ResolvedAt = nil
				card.EffectiveAt = nil
				card.Note = "演示：促销规则仍在整理"
			}
			if err := tx.Create(card).Error; err != nil {
				return err
			}
			cards[key] = card
			if err := tx.Create(&data.ProblemEvent{ProblemID: card.ID, Kind: "seed", Detail: "合成演示数据：预设处理时间线", CreatedAt: effective}).Error; err != nil {
				return err
			}
		}
		for i, row := range rows {
			comment := data.Comment{DatasetID: datasetID, Content: row.Content, Author: fmt.Sprintf("演示用户%03d", i%300+1), Platform: "虚构商城",
				Timestamp: row.Timestamp, Sentiment: row.Sentiment, Topics: []string{row.Theme}, Keywords: []string{}, Analyzed: true,
				SourceID: row.ID, CreatedAt: row.CreatedAt, UpdatedAt: row.CreatedAt}
			if err := tx.Create(&comment).Error; err != nil {
				return err
			}
			if err := tx.Create(&data.ProblemCommentLink{CommentID: comment.ID, ProblemID: cards[row.Theme].ID, AssignedAt: row.CreatedAt}).Error; err != nil {
				return err
			}
			if row.Theme == "客服与售后" && row.Sentiment == "neg" && !row.Timestamp.Before(effective) && row.CreatedAt.After(effective) {
				at, id := row.CreatedAt, comment.ID
				cards[row.Theme].RecurrenceAt, cards[row.Theme].RecurrenceCommentID = &at, &id
				if err := tx.Create(&data.ProblemEvent{ProblemID: cards[row.Theme].ID, Kind: "recurrence", Detail: fmt.Sprintf("修复后出现新增同类负面反馈，评论 #%d", id), CreatedAt: at}).Error; err != nil {
					return err
				}
			}
		}
		for _, card := range cards {
			if card.RecurrenceAt != nil {
				if err := tx.Model(card).Updates(map[string]any{"recurrenceAt": card.RecurrenceAt, "recurrenceCommentId": card.RecurrenceCommentID}).Error; err != nil {
					return err
				}
			}
		}
		return data.BumpDataVersion(tx, datasetID)
	})
}

func main() {
	directory := flag.String("out", filepath.Join("demo-data", "after-sales"), "CSV 输出目录")
	seedDB := flag.Bool("seed", false, "同时写入 MySQL 合成案例")
	portfolio := flag.Bool("portfolio", false, "生成作品集专用 CSV，配合 -seed 写入已分类案例")
	flag.Parse()
	if *portfolio {
		if *directory == filepath.Join("demo-data", "after-sales") {
			*directory = filepath.Join("..", "docs", "yanshi", "data")
		}
		if err := writePortfolio(*directory); err != nil {
			log.Fatal(err)
		}
		if *seedDB {
			db, err := demoDB()
			if err != nil {
				log.Fatal(err)
			}
			id, err := seedPortfolio(db)
			if err != nil {
				log.Fatal(err)
			}
			fmt.Printf("作品集合成数据集：%s，打开 /problems?dataset=%s 或 /wiki?dataset=%s\n", id, id, id)
		}
		return
	}
	rows, effective := examples()
	if len(rows) != 1500 {
		log.Fatalf("生成数量错误：%d", len(rows))
	}
	if err := writeFiles(*directory, rows, effective); err != nil {
		log.Fatal(err)
	}
	if *seedDB {
		if err := seed(rows, effective); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Printf("已生成 %d 条合成反馈：%s\n", len(rows), *directory)
}
