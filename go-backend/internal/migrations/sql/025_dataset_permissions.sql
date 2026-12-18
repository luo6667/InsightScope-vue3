CREATE TABLE IF NOT EXISTS dataset_permissions (
  userId BIGINT UNSIGNED NOT NULL,
  datasetId VARCHAR(32) NOT NULL,
  permission VARCHAR(32) NOT NULL,
  PRIMARY KEY (userId, datasetId, permission),
  KEY dataset_permissions_dataset (datasetId, permission)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
