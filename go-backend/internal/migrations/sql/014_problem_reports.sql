CREATE TABLE IF NOT EXISTS problem_reports (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  datasetId VARCHAR(32) NOT NULL,
  content MEDIUMTEXT NOT NULL,
  metrics JSON NOT NULL,
  referencesJson JSON NOT NULL,
  createdAt DATETIME(3) NOT NULL,
  KEY problem_reports_dataset (datasetId, createdAt)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
