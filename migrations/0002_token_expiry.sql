-- Token 过期与 RAW 独立授权
ALTER TABLE tokens ADD COLUMN expires_at TEXT;
ALTER TABLE tokens ADD COLUMN raw_allowed INTEGER NOT NULL DEFAULT 0;