CREATE TABLE IF NOT EXISTS rules (
    rule_id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    name TEXT NOT NULL,
    symbols_json TEXT NOT NULL,
    condition_json TEXT NOT NULL,
    mode TEXT NOT NULL,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS rule_states (
    rule_id TEXT NOT NULL,
    symbol TEXT NOT NULL,
    matched INTEGER NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (rule_id, symbol)
);

CREATE TABLE IF NOT EXISTS alerts (
    alert_id TEXT PRIMARY KEY,
    rule_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    symbol TEXT NOT NULL,
    triggered_at TEXT NOT NULL,
    detected_at TEXT NOT NULL,
    values_json TEXT NOT NULL,
    UNIQUE (rule_id, symbol, triggered_at)
);

CREATE TABLE IF NOT EXISTS symbol_state (
    symbol TEXT PRIMARY KEY,
    last_tick_ts TEXT NOT NULL,
    snapshot_json TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS market_cache (
    cache_key TEXT PRIMARY KEY,
    payload_json TEXT NOT NULL,
    fetched_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS seen_news (
    symbol TEXT NOT NULL,
    news_key TEXT NOT NULL,
    published_at TEXT NOT NULL,
    seen_at TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (symbol, news_key)
);

CREATE INDEX IF NOT EXISTS idx_alerts_user_detected ON alerts (user_id, detected_at);
CREATE INDEX IF NOT EXISTS idx_rules_user ON rules (user_id);