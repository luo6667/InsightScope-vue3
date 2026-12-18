CREATE TABLE IF NOT EXISTS import_batches (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  datasetId VARCHAR(32) NOT NULL,
  fileName VARCHAR(255) NOT NULL DEFAULT '',
  totalCount INT NOT NULL,
  addedCount INT NOT NULL,
  skippedCount INT NOT NULL,
  failedCount INT NOT NULL,
  errorsJson JSON NOT NULL,
  createdAt DATETIME(3) NOT NULL,
  KEY import_batches_dataset (datasetId, createdAt)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
