CREATE TABLE IF NOT EXISTS triage_events (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  issueId BIGINT UNSIGNED NOT NULL,
  oldStatus VARCHAR(20) NOT NULL,
  newStatus VARCHAR(20) NOT NULL,
  oldPriority VARCHAR(20) NOT NULL,
  newPriority VARCHAR(20) NOT NULL,
  note TEXT NOT NULL,
  createdAt DATETIME(3) NOT NULL,
  KEY triage_issue_time (issueId, createdAt)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
