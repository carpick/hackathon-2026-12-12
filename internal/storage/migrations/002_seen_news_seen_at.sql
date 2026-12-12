ALTER TABLE seen_news ADD COLUMN seen_at TEXT NOT NULL DEFAULT '';
UPDATE seen_news SET seen_at = published_at WHERE seen_at = '';