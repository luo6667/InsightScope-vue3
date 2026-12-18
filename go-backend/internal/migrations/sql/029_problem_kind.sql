ALTER TABLE problem_cards ADD COLUMN kind VARCHAR(16) NOT NULL DEFAULT 'problem', ADD KEY problem_cards_kind (datasetId, kind);
