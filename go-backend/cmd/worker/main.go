package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"insightscope/go-backend/internal/alerts"
	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/api"
	"insightscope/go-backend/internal/migrations"
	"insightscope/go-backend/internal/realtime"
	"insightscope/go-backend/internal/tasks"
)

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func main() {
	dsn := (&mysqlDriver.Config{User: env("MYSQL_USER", "root"), Passwd: env("MYSQL_PASSWORD", "1234"), Net: "tcp",
		Addr: env("MYSQL_HOST", "127.0.0.1") + ":" + env("MYSQL_PORT", "3306"), DBName: env("MYSQL_DATABASE", "plfx"),
		ParseTime: true, Loc: time.UTC, Params: map[string]string{"charset": "utf8mb4"}}).FormatDSN()
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("MySQL connection failed: ", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatal(err)
	}
	if err := migrations.CheckApplied(context.Background(), sqlDB); err != nil {
		log.Fatal(err)
	}
	if !db.Migrator().HasTable("analysis_job_secrets") || !db.Migrator().HasTable("dataset_versions") || !db.Migrator().HasTable("import_jobs") || !db.Migrator().HasColumn("workflow_jobs", "evaluationRunId") || !db.Migrator().HasColumn("evaluation_predictions", "correct") {
		log.Fatal("run go run ./cmd/migrate before starting the worker")
	}
	credentials, err := analysis.LoadCredentials(os.Getenv, filepath.Join(".local", "analysis.key"))
	if err != nil {
		log.Fatal(err)
	}
	redisAddr := env("REDIS_ADDR", "127.0.0.1:6379")
	redisPassword := os.Getenv("REDIS_PASSWORD")
	redisClient := redis.NewClient(&redis.Options{Addr: redisAddr, Password: redisPassword})
	defer redisClient.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Fatal("Redis connection failed: ", err)
	}
	queue := asynq.NewClient(asynq.RedisClientOpt{Addr: redisAddr, Password: redisPassword})
	defer queue.Close()
	if err := api.RecoverImportJobs(context.Background(), db, tasks.Client{Queue: queue}, true); err != nil {
		log.Fatal("import job recovery failed: ", err)
	}
	publisher := realtime.Publisher{Redis: redisClient}
	worker := analysis.Worker{DB: db, Credentials: credentials, Events: publisher, Locks: analysis.RedisLocks{Redis: redisClient}, Alerts: &alerts.Engine{DB: db, Events: publisher}, CacheVersioning: true}
	server := asynq.NewServer(asynq.RedisClientOpt{Addr: redisAddr, Password: redisPassword}, asynq.Config{Concurrency: 4, Queues: map[string]int{"analysis": 1, "feed": 1, "import": 1, "workflow": 1, "wiki": 1}})
	mux := asynq.NewServeMux()
	mux.HandleFunc(tasks.AnalysisType, worker.Handle)
	feedWorker := api.Server{DB: db, FeedRedis: redisClient, StatsRedis: redisClient, Events: publisher, Alerts: worker.Alerts}
	mux.HandleFunc(tasks.FeedType, feedWorker.HandleFeed)
	mux.HandleFunc(tasks.ImportType, feedWorker.HandleImport)
	workflowWorker := api.Server{DB: db, AuthEnabled: true, Credentials: credentials, Alerts: worker.Alerts,
		WorkflowReferences: os.Getenv("WORKFLOW_CLASSIFICATION_REFERENCES") == "1",
	}
	mux.HandleFunc(tasks.WorkflowType, workflowWorker.HandleWorkflow)
	mux.HandleFunc(tasks.WikiType, workflowWorker.HandleWiki)
	if err := api.RecoverWorkflows(context.Background(), db, tasks.Client{Queue: queue, WorkflowInspector: asynq.NewInspectorFromRedisClient(redisClient)}); err != nil {
		log.Fatal(err)
	}
	log.Fatal(server.Run(mux))
}
