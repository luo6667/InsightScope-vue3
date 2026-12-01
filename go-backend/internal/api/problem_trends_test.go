package api

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"insightscope/go-backend/internal/data"
)

func TestProblemTrendUsesCommentTimeEvenWhenResolvedLater(t *testing.T) {
	server, mock := writeTestServer(t)
	effective := time.Now().UTC().Add(-15 * 24 * time.Hour)
	resolved := time.Now().UTC().Add(-time.Hour)
	card := data.ProblemCard{ID: 42, Status: "resolved", EffectiveAt: &effective, ResolvedAt: &resolved}
	query := "SELECT COUNT\\(\\*\\) AS total.*FROM `comments`.*comments.timestamp >= \\?.*comments.timestamp < \\?"
	mock.ExpectQuery(query).WithArgs(card.ID, effective.Add(-7*24*time.Hour), effective).
		WillReturnRows(sqlmock.NewRows([]string{"total", "negative"}).AddRow(4, 3))
	mock.ExpectQuery(query).WithArgs(card.ID, effective, effective.Add(7*24*time.Hour)).
		WillReturnRows(sqlmock.NewRows([]string{"total", "negative"}).AddRow(5, 1))
	before, after, state, err := problemTrendCounts(context.Background(), server.DB, card)
	if err != nil || state != "complete" || before.Total != 4 || after.Total != 5 {
		t.Fatalf("before=%+v after=%+v state=%s err=%v", before, after, state, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
