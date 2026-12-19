package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	sio "github.com/zishang520/socket.io/servers/socket/v3"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"insightscope/go-backend/internal/alerts"
	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/api"
	"insightscope/go-backend/internal/config"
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
	if err := config.CheckProduction(os.Getenv); err != nil {
		log.Fatal("production config invalid: ", err)
	}
	// Existing Sequelize schema is deliberately read-only at startup.
	dsn := (&mysqlDriver.Config{
		User: env("MYSQL_USER", "root"), Passwd: env("MYSQL_PASSWORD", "1234"),
		Net: "tcp", Addr: env("MYSQL_HOST", "127.0.0.1") + ":" + env("MYSQL_PORT", "3306"),
		DBName: env("MYSQL_DATABASE", "plfx"), ParseTime: true, Loc: time.UTC,
		Params: map[string]string{"charset": "utf8mb4"},
	}).FormatDSN()
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("MySQL connection failed: ", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatal("MySQL connection failed: ", err)
	}
	if err := migrations.CheckApplied(context.Background(), sqlDB); err != nil {
		log.Fatal(err)
	}
	if !db.Migrator().HasTable("analysis_job_secrets") || !db.Migrator().HasTable("dataset_versions") ||
		!db.Migrator().HasTable("dataset_reports") ||
		!db.Migrator().HasTable("import_batches") || !db.Migrator().HasTable("comment_origins") || !db.Migrator().HasTable("problem_cards") || !db.Migrator().HasColumn("problem_cards", "groupKey") ||
		!db.Migrator().HasTable("problem_comment_links") || !db.Migrator().HasTable("problem_events") || !db.Migrator().HasTable("problem_reports") || !db.Migrator().HasTable("alert_evidence") ||
		!db.Migrator().HasTable("users") || !db.Migrator().HasTable("user_sessions") || !db.Migrator().HasColumn("problem_cards", "effectiveAt") ||
		!db.Migrator().HasTable("classification_labels") || !db.Migrator().HasTable("import_previews") || !db.Migrator().HasTable("import_jobs") ||
		!db.Migrator().HasTable("dataset_permissions") || !db.Migrator().HasColumn("import_previews", "datasetId") || !db.Migrator().HasColumn("import_previews", "createdBy") ||
		!db.Migrator().HasColumn("problem_cards", "mergedInto") || !db.Migrator().HasColumn("problem_cards", "kind") || !db.Migrator().HasColumn("problem_comment_links", "source") || !db.Migrator().HasColumn("problem_comment_links", "evidence") ||
		!db.Migrator().HasTable("evaluation_runs") || !db.Migrator().HasColumn("evaluation_predictions", "resolvedProblemId") ||
		!db.Migrator().HasColumn("evaluation_predictions", "correct") || !db.Migrator().HasColumn("workflow_jobs", "evaluationRunId") ||
		!db.Migrator().HasColumn("replay_sessions", "leaseUntil") || !db.Migrator().HasTable("replay_items") {
		log.Fatal("run go run ./cmd/migrate before starting the API")
	}
	redisClient := redis.NewClient(&redis.Options{Addr: env("REDIS_ADDR", "127.0.0.1:6379"), Password: os.Getenv("REDIS_PASSWORD")})
	defer redisClient.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Fatal("Redis connection failed: ", err)
	}
	credentials, err := analysis.LoadCredentials(os.Getenv, filepath.Join(".local", "analysis.key"))
	if err != nil {
		log.Fatal(err)
	}
	queue := asynq.NewClient(asynq.RedisClientOpt{Addr: env("REDIS_ADDR", "127.0.0.1:6379"), Password: os.Getenv("REDIS_PASSWORD")})
	defer queue.Close()
	if err := tasks.Recover(context.Background(), db, tasks.Client{Queue: queue}); err != nil {
		log.Fatal("analysis job recovery failed: ", err)
	}
	port := env("PORT", "5176")
	rateLimit, _ := strconv.Atoi(os.Getenv("RATE_LIMIT_PER_MIN"))
	origins := strings.Split(env("CORS_ORIGIN", "http://localhost:3000,http://127.0.0.1:3000,http://localhost:5175,http://localhost:5176"), ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}
	socket := realtime.NewSessionServer(db, origins)
	defer socket.Close(nil)
	busContext, stopBus := context.WithCancel(context.Background())
	defer stopBus()
	go (realtime.Bus{Redis: redisClient, Socket: socket}).Run(busContext)
	publisher := realtime.Publisher{Redis: redisClient}
	server := api.Server{DB: db, AuthEnabled: true, RealtimeHandler: socket.ServeHandler(nil), DisconnectUser: func(id uint64) { socket.In(sio.Room("user:" + strconv.FormatUint(id, 10))).DisconnectSockets(true) }, CORSOrigins: origins,
		Credentials: credentials, Queue: tasks.Client{Queue: queue}, WorkflowQueue: tasks.Client{Queue: queue, WorkflowInspector: asynq.NewInspectorFromRedisClient(redisClient)}, WikiQueue: tasks.Client{Queue: queue}, FeedQueue: tasks.Client{Queue: queue}, ImportQueue: tasks.Client{Queue: queue}, Events: publisher, FeedRedis: redisClient, StatsRedis: redisClient, Alerts: &alerts.Engine{DB: db, Events: publisher}, RateLimitPerMin: rateLimit, RedisPing: func(ctx context.Context) error { return redisClient.Ping(ctx).Err() }}
	server.Simulator = &api.Simulator{DB: db, Events: publisher}
	server.WikiLocalEmbeddings = os.Getenv("WIKI_LOCAL_EMBEDDINGS") == "1"
	if err := api.RecoverWorkflows(context.Background(), db, server.WorkflowQueue); err != nil {
		log.Fatal("workflow recovery failed: ", err)
	}
	if err := api.RecoverImportJobs(context.Background(), db, tasks.Client{Queue: queue}, false); err != nil {
		log.Fatal("import job recovery failed: ", err)
	}
	log.Fatal(server.Router().Run(":" + port))
}
