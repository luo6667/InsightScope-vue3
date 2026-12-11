CREATE TABLE IF NOT EXISTS workflow_items (
  jobId BIGINT UNSIGNED NOT NULL,
  commentId BIGINT UNSIGNED NOT NULL,
  content TEXT NOT NULL,
  analysisStatus VARCHAR(20) NOT NULL,
  status VARCHAR(20) NOT NULL,
  kind VARCHAR(20) NOT NULL,
  problemId BIGINT UNSIGNED NULL,
  reason TEXT NOT NULL,
  errorMessage TEXT NOT NULL,
  updatedAt DATETIME(3) NOT NULL,
  PRIMARY KEY (jobId, commentId),
  KEY workflow_pending (jobId, status)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
