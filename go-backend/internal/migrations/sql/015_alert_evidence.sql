CREATE TABLE IF NOT EXISTS alert_evidence (
  alertId BIGINT UNSIGNED NOT NULL,
  commentId BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (alertId, commentId),
  KEY alert_evidence_comment (commentId)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
