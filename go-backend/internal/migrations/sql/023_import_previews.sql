CREATE TABLE IF NOT EXISTS import_previews (
  id CHAR(43) NOT NULL PRIMARY KEY,
  fileName VARCHAR(255) NOT NULL,
  filePath VARCHAR(1024) NOT NULL,
  mappingJson TEXT NOT NULL,
  totalCount INT NOT NULL,
  validCount INT NOT NULL,
  invalidCount INT NOT NULL,
  errorsJson TEXT NOT NULL,
  createdAt DATETIME(3) NOT NULL,
  expiresAt DATETIME(3) NOT NULL,
  KEY import_previews_expiry (expiresAt)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
