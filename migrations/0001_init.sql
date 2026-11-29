-- Print Agent 初始 Schema（SQLite）
-- 所有时间戳为 UTC RFC3339 文本；JSON 字段以 TEXT 存储。

-- 键值设置（运行模式、初始化状态等）
CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- 管理员账户（仅一条，首次启动初始化）
CREATE TABLE IF NOT EXISTS admin (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    username      TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL
);

-- API Token（服务端集成用，长期有效，可撤销）
CREATE TABLE IF NOT EXISTS tokens (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    role         TEXT NOT NULL DEFAULT 'operator',
    created_at   TEXT NOT NULL,
    last_used_at TEXT,
    revoked      INTEGER NOT NULL DEFAULT 0
);

-- 配对客户端（手机/平板/临时客户端，可过期、可撤销）
CREATE TABLE IF NOT EXISTS clients (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    token_hash  TEXT NOT NULL UNIQUE,
    permissions TEXT NOT NULL DEFAULT '{}',
    paired_at   TEXT NOT NULL,
    expires_at  TEXT,
    revoked     INTEGER NOT NULL DEFAULT 0,
    last_seen_at TEXT
);

-- 打印机（系统打印机与网络打印机统一抽象）
CREATE TABLE IF NOT EXISTS printers (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    driver       TEXT NOT NULL,
    uri          TEXT NOT NULL DEFAULT '',
    config       TEXT NOT NULL DEFAULT '{}',
    capabilities TEXT NOT NULL DEFAULT '{}',
    is_system    INTEGER NOT NULL DEFAULT 0,
    enabled      INTEGER NOT NULL DEFAULT 1,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

-- 打印机级访问控制（客户端粒度；RAW 独立授权）
CREATE TABLE IF NOT EXISTS printer_acl (
    printer_id TEXT NOT NULL,
    client_id  TEXT NOT NULL,
    can_print  INTEGER NOT NULL DEFAULT 1,
    can_raw    INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (printer_id, client_id)
);

-- 打印任务（持久化队列，状态机见 internal/job）
CREATE TABLE IF NOT EXISTS jobs (
    id              TEXT PRIMARY KEY,
    printer_id      TEXT NOT NULL,
    idempotency_key TEXT UNIQUE,
    status          TEXT NOT NULL,
    document_name   TEXT NOT NULL,
    document_format TEXT NOT NULL,
    file_id         TEXT,
    options         TEXT NOT NULL DEFAULT '{}',
    copies          INTEGER NOT NULL DEFAULT 1,
    error           TEXT NOT NULL DEFAULT '',
    driver_job_id   TEXT NOT NULL DEFAULT '',
    retry_count     INTEGER NOT NULL DEFAULT 0,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    submitted_at    TEXT,
    completed_at    TEXT
);
CREATE INDEX IF NOT EXISTS idx_jobs_printer_status ON jobs(printer_id, status);
CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status);

-- 上传文件元数据（实际字节存于 filestore 目录）
CREATE TABLE IF NOT EXISTS files (
    id            TEXT PRIMARY KEY,
    original_name TEXT NOT NULL,
    stored_name   TEXT NOT NULL,
    size          INTEGER NOT NULL,
    sha256        TEXT NOT NULL,
    mime          TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    expires_at    TEXT NOT NULL
);

-- 审计日志
CREATE TABLE IF NOT EXISTS audit_log (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    ts       TEXT NOT NULL,
    actor    TEXT NOT NULL,
    action   TEXT NOT NULL,
    resource TEXT NOT NULL DEFAULT '',
    detail   TEXT NOT NULL DEFAULT '',
    ip       TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_audit_ts ON audit_log(ts);