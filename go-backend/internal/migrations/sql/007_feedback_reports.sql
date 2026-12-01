CREATE TABLE IF NOT EXISTS feedback_reports (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  repositoryId BIGINT UNSIGNED NOT NULL,
  content MEDIUMTEXT NOT NULL,
  metrics JSON NOT NULL,
  referencesJson JSON NOT NULL,
  createdAt DATETIME(3) NOT NULL,
  KEY feedback_report_repo_time (repositoryId, createdAt)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
