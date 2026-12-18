ALTER TABLE problem_cards
  ADD COLUMN assigneeId BIGINT UNSIGNED NULL,
  ADD COLUMN dueAt DATETIME(3) NULL,
  ADD COLUMN resolvedAt DATETIME(3) NULL,
  ADD COLUMN effectiveAt DATETIME(3) NULL,
  ADD COLUMN recurrenceAt DATETIME(3) NULL,
  ADD COLUMN recurrenceCommentId BIGINT UNSIGNED NULL,
  ADD KEY problem_cards_assignee (assigneeId, status, dueAt);
