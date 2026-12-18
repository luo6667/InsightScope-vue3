ALTER TABLE problem_cards ADD COLUMN mergedInto BIGINT UNSIGNED NULL, ADD KEY problem_cards_merged_into (mergedInto);
