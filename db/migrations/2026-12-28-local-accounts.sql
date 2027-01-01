-- ═══════════════════════════════════════════════════════════════════
-- 用户名 + 密码登录换成身份内核：两处加列、内核自己的 7 张表
--
-- 只加列、加表，不改已有的列：旧版程序在新结构上照常运行，所以先跑本文件、再换程序。
-- ⚠️ 反过来不行：新版启动时核对内核的表，没建好就起不来。
-- TiDB 的一条 ALTER 只做一件事，下面因此拆成多条。
--
-- ⚠️ 只能执行一次。第 2 步做到一半断掉的话，先删掉已经建出来的 idp_ 开头的表，再从第 2 步重来。
-- ═══════════════════════════════════════════════════════════════════

-- ── 0. 执行前检查：两条都应当是 0 ─────────────────────────────────────
SELECT COUNT(*) AS columns_already_there
  FROM information_schema.columns
 WHERE table_schema = DATABASE()
   AND ((table_name = 'users' AND column_name = 'must_change')
     OR (table_name = 'user_sessions' AND column_name IN ('authenticated_at', 'upstream')));
SELECT COUNT(*) AS tables_already_there
  FROM information_schema.tables
 WHERE table_schema = DATABASE() AND table_name LIKE 'idp\_%';

-- ── 1. 加列 ──────────────────────────────────────────────────────────
-- 下次登录要先改口令
ALTER TABLE users ADD COLUMN must_change TINYINT(1) NOT NULL DEFAULT 0;
-- 会话是哪一刻、经哪里认证的；已有的会话是 NULL
ALTER TABLE user_sessions ADD COLUMN authenticated_at DATETIME NULL;
ALTER TABLE user_sessions ADD COLUMN upstream VARCHAR(32) NULL;

-- ── 2. 内核的表（由内核给出，⛔ 不改）───────────────────────────────────
CREATE TABLE IF NOT EXISTS idp_schema_versions (
  component VARCHAR(32) NOT NULL,
  version   INT         NOT NULL,
  PRIMARY KEY (component, version)
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_passwords (
  user_id       VARBINARY(128) NOT NULL PRIMARY KEY,
  password_hash VARBINARY(255) NOT NULL,
  must_change   TINYINT        NOT NULL DEFAULT 0,
  changed_at    BIGINT         NULL,
  CHECK (LENGTH(user_id) >= 1),
  CHECK (must_change IN (0, 1))
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_flows (
  flow_key   VARBINARY(128) NOT NULL PRIMARY KEY,
  value      BLOB           NOT NULL,
  nonce      VARBINARY(64)  NOT NULL,
  expires_at BIGINT         NOT NULL,
  KEY idp_local_flows_expires (expires_at),
  CHECK (LENGTH(flow_key) >= 1)
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_counters (
  dimension     VARBINARY(32)  NOT NULL,
  counter_key   VARBINARY(255) NOT NULL,
  fail_count    BIGINT         NOT NULL,
  first_fail_at BIGINT         NOT NULL,
  decay_from    BIGINT         NOT NULL,
  PRIMARY KEY (dimension, counter_key),
  KEY idp_local_counters_decay (decay_from),
  CHECK (LENGTH(dimension) >= 1)
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_codes (
  purpose     VARBINARY(64)   NOT NULL,
  subject     VARBINARY(255)  NOT NULL,
  id          VARBINARY(64)   NOT NULL,
  code_hash   VARBINARY(64)   NOT NULL,
  payload     VARBINARY(1024) NOT NULL DEFAULT '',
  attempts    BIGINT          NOT NULL DEFAULT 0,
  expires_at  BIGINT          NOT NULL,
  consumed_at BIGINT          NULL,
  PRIMARY KEY (purpose, subject),
  UNIQUE KEY idp_local_codes_id (id),
  KEY idp_local_codes_subject (subject),
  KEY idp_local_codes_expires (expires_at),
  CHECK (LENGTH(purpose) >= 1)
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_sessions (
  id                 VARBINARY(64)  NOT NULL PRIMARY KEY,
  user_id            VARBINARY(128) NOT NULL,
  refresh_hash       VARBINARY(64)  NOT NULL,
  prev_hash          VARBINARY(64)  NULL,
  family_hash        VARBINARY(64)  NULL,
  created_at         BIGINT         NOT NULL,
  last_active_at     BIGINT         NOT NULL,
  expires_at         BIGINT         NOT NULL,
  rotated_at         BIGINT         NULL,
  device_description VARBINARY(1024) NOT NULL DEFAULT '',
  device_source      VARBINARY(255) NOT NULL DEFAULT '',
  methods            VARBINARY(255) NOT NULL DEFAULT '',
  assurance_level    INT            NOT NULL DEFAULT 0,
  authenticated_at   BIGINT         NULL,
  revoked            TINYINT        NOT NULL DEFAULT 0,
  UNIQUE KEY idp_local_sessions_hash (refresh_hash),
  UNIQUE KEY idp_local_sessions_family (family_hash),
  KEY idp_local_sessions_user (user_id),
  KEY idp_local_sessions_prev (prev_hash),
  KEY idp_local_sessions_expires (expires_at),
  CHECK (LENGTH(user_id) >= 1),
  CHECK (revoked IN (0, 1))
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

CREATE TABLE idp_local_epochs (
  epoch_key VARBINARY(128) NOT NULL PRIMARY KEY,
  epoch     BIGINT         NOT NULL,
  KEY idp_local_epochs_epoch (epoch)
) DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_bin;

INSERT INTO idp_schema_versions (component, version) VALUES ('localaccount', 1);

-- ── 3. 核对：应当是 7 张表、版本 1 ─────────────────────────────────────
SELECT COUNT(*) AS kernel_tables
  FROM information_schema.tables
 WHERE table_schema = DATABASE() AND table_name LIKE 'idp\_%';
SELECT component, version FROM idp_schema_versions;

-- ── 4. 收尾（换成新版并且不会再退回之后，手动执行）────────────────────────
-- 旧版用的两张表，新版不读也不写。⚠️ 退回旧版要用它们，所以不随换版一起删。
-- DROP TABLE login_failures;
-- DROP TABLE verification_tokens;

-- ── 撤回（逐条手动执行；先确认没有新版程序在运行）────────────────────────
-- ⚠️ 换成新版之后用密码登录过的账号，口令哈希已经升级，旧版认不出来，要重新设口令。先看有几个：
-- SELECT COUNT(*) FROM users WHERE password_hash LIKE '$argon2id$%';
-- DROP TABLE idp_local_passwords, idp_local_flows, idp_local_counters, idp_local_codes,
--            idp_local_sessions, idp_local_epochs, idp_schema_versions;
-- ALTER TABLE user_sessions DROP COLUMN upstream;
-- ALTER TABLE user_sessions DROP COLUMN authenticated_at;
-- ALTER TABLE users DROP COLUMN must_change;
