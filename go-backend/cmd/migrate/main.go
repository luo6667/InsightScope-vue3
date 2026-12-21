package main

import (
	"context"
	"database/sql"
	"flag"
	"log"
	"os"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/migrations"
)

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func main() {
	bootstrap := flag.Bool("bootstrap-demo", false, "仅在空的 plfx_demo 数据库创建演示所需的旧版基础表")
	flag.Parse()
	database := env("MYSQL_DATABASE", "plfx")
	dsn := (&mysqlDriver.Config{User: env("MYSQL_USER", "root"), Passwd: env("MYSQL_PASSWORD", "1234"), Net: "tcp",
		Addr: env("MYSQL_HOST", "127.0.0.1") + ":" + env("MYSQL_PORT", "3306"), DBName: database,
		ParseTime: true, Loc: time.UTC, Params: map[string]string{"charset": "utf8mb4"}}).FormatDSN()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if *bootstrap {
		if database != "plfx_demo" {
			log.Fatal("-bootstrap-demo 仅支持 plfx_demo")
		}
		if err := bootstrapDemo(ctx, db); err != nil {
			log.Fatal("demo setup failed: ", err)
		}
	}
	if err := migrations.Apply(ctx, db); err != nil {
		log.Fatal("migration failed: ", err)
	}
	log.Print("migrations applied")
}

func bootstrapDemo(ctx context.Context, db *sql.DB) error {
	var tables int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()").Scan(&tables); err != nil {
		return err
	}
	if tables > 0 {
		return nil
	}
	orm, err := gorm.Open(mysql.New(mysql.Config{Conn: db}), &gorm.Config{})
	if err != nil {
		return err
	}
	return orm.WithContext(ctx).AutoMigrate(&data.Dataset{}, &data.Comment{}, &data.AnalysisJob{}, &data.Alert{}, &data.AlertRule{})
}
