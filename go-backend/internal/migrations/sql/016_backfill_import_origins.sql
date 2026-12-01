INSERT IGNORE INTO comment_origins (commentId, datasetId, dedupHash, batchId, sourceId, sourceUrl, createdAt)
SELECT c.id, c.datasetId,
  SHA2(IF(c.sourceId <> '', CONCAT('id:', TRIM(c.sourceId)), CONCAT('content:', TRIM(c.content), '|author:', TRIM(c.author), '|platform:', TRIM(c.platform))), 256),
  0, c.sourceId, '', CURRENT_TIMESTAMP(3)
FROM comments c JOIN datasets d ON d.id = c.datasetId
WHERE d.type = 'imported';
