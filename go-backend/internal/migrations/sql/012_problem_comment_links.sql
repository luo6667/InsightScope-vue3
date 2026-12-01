CREATE TABLE IF NOT EXISTS problem_comment_links (
  commentId BIGINT UNSIGNED NOT NULL PRIMARY KEY,
  problemId BIGINT UNSIGNED NOT NULL,
  assignedAt DATETIME(3) NOT NULL,
  KEY problem_comment_links_problem (problemId)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
