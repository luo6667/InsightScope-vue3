CREATE TABLE IF NOT EXISTS import_jobs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  previewId CHAR(43) NOT NULL,
  datasetId VARCHAR(32) NOT NULL,
  batchId BIGINT UNSIGNED NOT NULL,
  status VARCHAR(24) NOT NULL,
  totalCount INT NOT NULL,
  processedCount INT NOT NULL DEFAULT 0,
  addedCount INT NOT NULL DEFAULT 0,
  skippedCount INT NOT NULL DEFAULT 0,
  failedCount INT NOT NULL DEFAULT 0,
  errorMessage TEXT NOT NULL,
  createdAt DATETIME(3) NOT NULL,
  updatedAt DATETIME(3) NOT NULL,
  KEY import_jobs_dataset (datasetId, createdAt),
  KEY import_jobs_status (status, updatedAt),
  UNIQUE KEY import_jobs_preview (previewId)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
