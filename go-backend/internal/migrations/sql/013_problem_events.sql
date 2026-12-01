CREATE TABLE IF NOT EXISTS problem_events (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  problemId BIGINT UNSIGNED NOT NULL,
  kind VARCHAR(20) NOT NULL,
  detail TEXT NOT NULL,
  createdAt DATETIME(3) NOT NULL,
  KEY problem_events_problem (problemId, createdAt)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
