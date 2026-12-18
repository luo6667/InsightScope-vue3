CREATE TABLE IF NOT EXISTS wiki_timeline (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  page_id BIGINT UNSIGNED NOT NULL,
  event_type VARCHAR(20) NOT NULL,
  note VARCHAR(200) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  KEY wiki_timeline_page (page_id, id),
  CONSTRAINT wiki_timeline_source FOREIGN KEY (page_id) REFERENCES wiki_pages (id) ON DELETE CASCADE
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
