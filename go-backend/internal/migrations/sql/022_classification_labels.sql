CREATE TABLE IF NOT EXISTS classification_labels (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  datasetId VARCHAR(32) NOT NULL,
  commentId BIGINT UNSIGNED NOT NULL,
  predictedProblemId BIGINT UNSIGNED NULL,
  goldProblemId BIGINT UNSIGNED NULL,
  reviewerId BIGINT UNSIGNED NULL,
  reviewedAt DATETIME(3) NULL,
  createdAt DATETIME(3) NOT NULL,
  UNIQUE KEY classification_labels_comment (commentId),
  KEY classification_labels_dataset (datasetId, reviewedAt)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
