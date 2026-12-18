CREATE TABLE IF NOT EXISTS wiki_links (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  from_page_id BIGINT UNSIGNED NOT NULL,
  to_page_id BIGINT UNSIGNED NOT NULL,
  link_type VARCHAR(20) NOT NULL,
  UNIQUE KEY wiki_links_pair (from_page_id, to_page_id, link_type),
  CONSTRAINT wiki_links_source FOREIGN KEY (from_page_id) REFERENCES wiki_pages (id) ON DELETE CASCADE,
  CONSTRAINT wiki_links_target FOREIGN KEY (to_page_id) REFERENCES wiki_pages (id) ON DELETE CASCADE
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
