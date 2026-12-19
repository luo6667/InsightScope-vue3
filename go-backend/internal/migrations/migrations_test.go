package migrations

import (
	"context"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCheckAppliedReportsMissingVersion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs("001_analysis_job_secrets.sql").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	err = CheckApplied(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "001_analysis_job_secrets.sql") || !strings.Contains(err.Error(), "go run ./cmd/migrate") {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestApplyRecordsVersionAfterSchemaChange(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT GET_LOCK").WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
	mock.ExpectExec("CREATE TABLE IF NOT EXISTS schema_migrations").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs("001_analysis_job_secrets.sql").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("CREATE TABLE IF NOT EXISTS analysis_job_secrets").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations").WithArgs("001_analysis_job_secrets.sql").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs("002_dataset_versions.sql").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("CREATE TABLE IF NOT EXISTS dataset_versions").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations").WithArgs("002_dataset_versions.sql").WillReturnResult(sqlmock.NewResult(0, 1))
	for _, item := range []struct{ version, table string }{
		{"003_github_repositories.sql", "github_repositories"},
		{"004_github_issues.sql", "github_issues"},
		{"005_github_issue_comments.sql", "github_issue_comments"},
		{"006_triage_events.sql", "triage_events"},
		{"007_feedback_reports.sql", "feedback_reports"},
		{"008_dataset_reports.sql", "dataset_reports"},
		{"009_import_batches.sql", "import_batches"},
		{"010_comment_origins.sql", "comment_origins"},
		{"011_problem_cards.sql", "problem_cards"},
		{"012_problem_comment_links.sql", "problem_comment_links"},
		{"013_problem_events.sql", "problem_events"},
		{"014_problem_reports.sql", "problem_reports"},
		{"015_alert_evidence.sql", "alert_evidence"},
	} {
		mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs(item.version).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS " + item.table).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("INSERT INTO schema_migrations").WithArgs(item.version).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs("016_backfill_import_origins.sql").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("INSERT IGNORE INTO comment_origins").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations").WithArgs("016_backfill_import_origins.sql").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs("017_problem_group_key.sql").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("ALTER TABLE problem_cards ADD COLUMN groupKey").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations").WithArgs("017_problem_group_key.sql").WillReturnResult(sqlmock.NewResult(0, 1))
	for _, item := range []struct{ version, table string }{
		{"018_users.sql", "users"},
		{"019_user_sessions.sql", "user_sessions"},
	} {
		mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs(item.version).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS " + item.table).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("INSERT INTO schema_migrations").WithArgs(item.version).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	for _, item := range []struct{ version, prefix string }{
		{"020_problem_workflow.sql", "ALTER TABLE problem_cards"},
		{"021_problem_actor.sql", "ALTER TABLE problem_events"},
	} {
		mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs(item.version).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec(item.prefix).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("INSERT INTO schema_migrations").WithArgs(item.version).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs("022_classification_labels.sql").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("CREATE TABLE IF NOT EXISTS classification_labels").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations").WithArgs("022_classification_labels.sql").WillReturnResult(sqlmock.NewResult(0, 1))
	for _, item := range []struct{ version, table string }{
		{"023_import_previews.sql", "import_previews"},
		{"024_import_jobs.sql", "import_jobs"},
		{"025_dataset_permissions.sql", "dataset_permissions"},
	} {
		mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs(item.version).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS " + item.table).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("INSERT INTO schema_migrations").WithArgs(item.version).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs("026_import_preview_scope.sql").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("ALTER TABLE import_previews ADD COLUMN datasetId").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations").WithArgs("026_import_preview_scope.sql").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs("027_problem_link_evidence.sql").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("ALTER TABLE problem_comment_links ADD COLUMN source").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations").WithArgs("027_problem_link_evidence.sql").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs("028_problem_merge.sql").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("ALTER TABLE problem_cards ADD COLUMN mergedInto").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations").WithArgs("028_problem_merge.sql").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs("029_problem_kind.sql").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("ALTER TABLE problem_cards ADD COLUMN kind").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("INSERT INTO schema_migrations").WithArgs("029_problem_kind.sql").WillReturnResult(sqlmock.NewResult(0, 1))
	for _, item := range []struct{ version, table string }{{"030_workflow_jobs.sql", "workflow_jobs"}, {"031_workflow_items.sql", "workflow_items"}} {
		mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs(item.version).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS " + item.table).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("INSERT INTO schema_migrations").WithArgs(item.version).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	for _, item := range []struct{ version, prefix string }{
		{"032_evaluation_runs.sql", "CREATE TABLE IF NOT EXISTS evaluation_runs"},
		{"033_evaluation_predictions.sql", "CREATE TABLE IF NOT EXISTS evaluation_predictions"},
		{"034_workflow_evaluation.sql", "ALTER TABLE workflow_jobs"},
		{"035_clear_legacy_reviews.sql", "UPDATE classification_labels"},
		{"036_replay_sessions.sql", "CREATE TABLE IF NOT EXISTS replay_sessions"},
		{"037_replay_items.sql", "CREATE TABLE IF NOT EXISTS replay_items"},
		{"038_problem_wiki.sql", "CREATE TABLE IF NOT EXISTS wiki_pages"},
		{"039_wiki_links.sql", "CREATE TABLE IF NOT EXISTS wiki_links"},
		{"040_wiki_timeline.sql", "CREATE TABLE IF NOT EXISTS wiki_timeline"},
		{"041_comment_sentiment_dimensions.sql", "ALTER TABLE comments ADD COLUMN sentimentDimensions JSON NULL"},
	} {
		mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM schema_migrations").WithArgs(item.version).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec(item.prefix).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("INSERT INTO schema_migrations").WithArgs(item.version).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	mock.ExpectExec("SELECT RELEASE_LOCK").WillReturnResult(sqlmock.NewResult(0, 0))
	if err := Apply(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
