CREATE TABLE IF NOT EXISTS github_repositories (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  datasetId VARCHAR(32) NOT NULL,
  owner VARCHAR(100) NOT NULL,
  repo VARCHAR(100) NOT NULL,
  lastSuccessAt DATETIME(3) NULL,
  lastError VARCHAR(500) NOT NULL DEFAULT '',
  lastCount INT NOT NULL DEFAULT 0,
  syncLeaseUntil DATETIME(3) NULL,
  createdAt DATETIME(3) NOT NULL,
  updatedAt DATETIME(3) NOT NULL,
  UNIQUE KEY github_repo_name (owner, repo),
  UNIQUE KEY github_repo_dataset (datasetId)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
