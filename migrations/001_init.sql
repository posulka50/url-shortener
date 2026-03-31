CREATE TABLE IF NOT EXISTS links (
    id           BIGSERIAL PRIMARY KEY,
    short_code   VARCHAR(16) UNIQUE NOT NULL,
    original_url TEXT        NOT NULL,
    expires_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_links_short_code ON links (short_code);

CREATE TABLE IF NOT EXISTS clicks (
    id         BIGSERIAL PRIMARY KEY,
    short_code VARCHAR(16)  NOT NULL,
    clicked_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    ip         VARCHAR(45),
    user_agent TEXT
);

CREATE INDEX IF NOT EXISTS idx_clicks_short_code ON clicks (short_code);
CREATE INDEX IF NOT EXISTS idx_clicks_clicked_at ON clicks (clicked_at DESC);
