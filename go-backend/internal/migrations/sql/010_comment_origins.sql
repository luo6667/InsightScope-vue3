CREATE TABLE IF NOT EXISTS comment_origins (
  commentId BIGINT UNSIGNED NOT NULL PRIMARY KEY,
  datasetId VARCHAR(32) NOT NULL,
  dedupHash CHAR(64) NOT NULL,
  batchId BIGINT UNSIGNED NOT NULL,
  sourceId VARCHAR(191) NOT NULL DEFAULT '',
  sourceUrl VARCHAR(1000) NOT NULL DEFAULT '',
  createdAt DATETIME(3) NOT NULL,
  UNIQUE KEY comment_origins_dedup (datasetId, dedupHash),
  KEY comment_origins_batch (batchId)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
