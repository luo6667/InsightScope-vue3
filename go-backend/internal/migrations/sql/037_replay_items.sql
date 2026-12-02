CREATE TABLE IF NOT EXISTS replay_items (
 sessionId BIGINT UNSIGNED NOT NULL,
 ordinal INT UNSIGNED NOT NULL,
 timestamp DATETIME(3) NOT NULL,
 payload LONGTEXT NOT NULL,
 PRIMARY KEY (sessionId, ordinal),
 KEY replay_time (sessionId, timestamp, ordinal)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
