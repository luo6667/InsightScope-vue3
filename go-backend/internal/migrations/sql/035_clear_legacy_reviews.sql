UPDATE classification_labels SET goldProblemId = NULL, reviewerId = NULL, reviewedAt = NULL WHERE reviewedAt IS NOT NULL;
