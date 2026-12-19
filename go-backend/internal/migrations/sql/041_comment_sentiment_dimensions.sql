-- NULL preserves comments created or analyzed before aspect-level analysis.
ALTER TABLE comments ADD COLUMN sentimentDimensions JSON NULL;
