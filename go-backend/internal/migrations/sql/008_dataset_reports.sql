CREATE TABLE IF NOT EXISTS dataset_reports (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  datasetId VARCHAR(32) NOT NULL,
  sourceKey VARCHAR(100) NOT NULL,
  datasetName VARCHAR(255) NOT NULL,
  content MEDIUMTEXT NOT NULL,
  metrics JSON NULL,
  createdAt DATETIME(3) NOT NULL,
  UNIQUE KEY dataset_report_source (datasetId, sourceKey),
  KEY dataset_report_time (datasetId, createdAt)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
