CREATE TABLE IF NOT EXISTS github_issue_comments (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  issueId BIGINT UNSIGNED NOT NULL,
  externalId BIGINT UNSIGNED NOT NULL,
  body MEDIUMTEXT NOT NULL,
  author VARCHAR(100) NOT NULL,
  htmlUrl VARCHAR(500) NOT NULL,
  githubCreatedAt DATETIME(3) NOT NULL,
  githubUpdatedAt DATETIME(3) NOT NULL,
  UNIQUE KEY github_comment_external (externalId),
  KEY github_comment_issue (issueId)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
