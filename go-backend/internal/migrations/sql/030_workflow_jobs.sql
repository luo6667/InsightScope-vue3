CREATE TABLE IF NOT EXISTS workflow_jobs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  datasetId VARCHAR(32) NOT NULL,
  actorId BIGINT UNSIGNED NULL,
  status VARCHAR(20) NOT NULL,
  stage VARCHAR(20) NOT NULL,
  total INT NOT NULL,
  attempt INT UNSIGNED NOT NULL DEFAULT 1,
  errorMessage TEXT NOT NULL,
  reportId BIGINT UNSIGNED NULL,
  nonce VARBINARY(32) NULL,
  ciphertext BLOB NULL,
  createdAt DATETIME(3) NOT NULL,
  updatedAt DATETIME(3) NOT NULL,
  KEY workflow_dataset (datasetId, status, id)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
