CREATE TABLE IF NOT EXISTS user_sessions (
  tokenHash CHAR(64) NOT NULL PRIMARY KEY,
  userId BIGINT UNSIGNED NOT NULL,
  expiresAt DATETIME(3) NOT NULL,
  createdAt DATETIME(3) NOT NULL,
  KEY user_sessions_user (userId),
  KEY user_sessions_expiry (expiresAt)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
