package alerts

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
)

func TestNegativeRateUsesOnlyAnalyzedComments(t *testing.T) {
	rows := make([]data.Comment, 20)
	for i := range rows {
		rows[i].Sentiment = "neu"
	}
	for i := 0; i < 5; i++ {
		rows[i].Analyzed = true
		rows[i].Sentiment = "neg"
	}
	if valid, rate := negativeRate(rows); valid != 5 || rate != 1 {
		t.Fatalf("valid=%d rate=%v", valid, rate)
	}
}

func TestImportKeywordsUseIndependentCooldownAndEvidence(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}

	const dataset = "7"
	const batch = 42
	mock.ExpectQuery("SELECT .* FROM .alert_rules.").WithArgs(dataset, true, "keyword").
		WillReturnRows(sqlmock.NewRows([]string{"type", "keyword"}).
			AddRow("keyword", "垃圾").AddRow("keyword", "退款").AddRow("keyword", "假货"))
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM .datasets..*FOR UPDATE").WithArgs(dataset, 1).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))

	cooldownCheck := func(keyword string, count int) {
		mock.ExpectQuery("SELECT count.* FROM .alerts..*triggeredAt").
			WithArgs(dataset, "keyword", "检测到敏感关键词「"+keyword+"」：%", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
	}
	batchHit := func(keyword string, commentID int) {
		mock.ExpectQuery("SELECT .* FROM .comments. JOIN comment_origins .*co.batchId").
			WithArgs(dataset, "%"+keyword+"%", batch, 1).
			WillReturnRows(sqlmock.NewRows([]string{"id", "content"}).AddRow(commentID, "反馈："+keyword))
	}
	evidenceCheck := func(keyword string, commentID, count int) {
		mock.ExpectQuery("SELECT count.* FROM .alerts. JOIN alert_evidence .*ae.commentId").
			WithArgs(dataset, "keyword", "检测到敏感关键词「"+keyword+"」：%", commentID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
	}
	cooldownCheck("垃圾", 1)
	cooldownCheck("退款", 0)
	batchHit("退款", 10)
	evidenceCheck("退款", 10, 1)
	cooldownCheck("假货", 0)
	batchHit("假货", 11)
	evidenceCheck("假货", 11, 0)
	mock.ExpectExec("INSERT INTO .alerts.").WillReturnResult(sqlmock.NewResult(30, 1))
	mock.ExpectExec("INSERT INTO .alert_evidence.").WithArgs(30, 11).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := (Engine{DB: db}).CheckImport(context.Background(), dataset, batch); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
