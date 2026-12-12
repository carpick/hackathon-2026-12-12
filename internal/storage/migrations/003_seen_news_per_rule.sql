CREATE TABLE IF NOT EXISTS seen_news_new (
    rule_id TEXT NOT NULL,
    symbol TEXT NOT NULL,
    news_key TEXT NOT NULL,
    published_at TEXT NOT NULL,
    seen_at TEXT NOT NULL,
    PRIMARY KEY (rule_id, symbol, news_key)
);

INSERT OR IGNORE INTO seen_news_new (rule_id, symbol, news_key, published_at, seen_at)
SELECT '', symbol, news_key, published_at, published_at FROM seen_news;

DROP TABLE seen_news;

ALTER TABLE seen_news_new RENAME TO seen_news;