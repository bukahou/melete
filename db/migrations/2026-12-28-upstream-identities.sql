-- ═══════════════════════════════════════════════════════════════════
-- 第三方登录直连上游：账号种类、稳定键、上游身份表
--
-- 只加列、加表，不改已有的列：旧版程序在新结构上照常运行，所以先跑本文件、再换程序。
-- TiDB 的一条 ALTER 只做一件事，下面因此拆成多条。
--
-- ⚠️ 第 1、2 步（加列、建表）只能执行一次；第 3 步（回填）可以反复执行 ——
--    换程序的途中旧版还会建出「种类未知」的账号，等旧版全部退出之后要再跑一次第 3、4 步。
-- ═══════════════════════════════════════════════════════════════════

-- ── 0. 执行前检查：两条都应当是 0 ─────────────────────────────────────
SELECT COUNT(*) AS columns_already_there
  FROM information_schema.columns
 WHERE table_schema = DATABASE() AND table_name = 'users'
   AND column_name IN ('kind', 'internal_id', 'upstream_email_verified');
SELECT COUNT(*) AS table_already_there
  FROM information_schema.tables
 WHERE table_schema = DATABASE() AND table_name = 'upstream_identities';

-- ── 1. users 加列 ────────────────────────────────────────────────────
-- 账号种类：0 未知 / 1 本地 / 2 第三方
ALTER TABLE users ADD COLUMN kind TINYINT NOT NULL DEFAULT 0;
-- 第三方账号的稳定键（按字节比较）；没有就是 NULL
ALTER TABLE users ADD COLUMN internal_id VARCHAR(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL;
ALTER TABLE users ADD UNIQUE KEY uk_internal_id (internal_id);
-- 上游说这个邮箱验证过没有；⛔ 与 email_verified（用户向本应用证明过的）无关
ALTER TABLE users ADD COLUMN upstream_email_verified TINYINT(1) NOT NULL DEFAULT 0;

-- ── 2. 上游身份表（两列按字节比较）─────────────────────────────────────
CREATE TABLE upstream_identities (
  provider   VARCHAR(32)  NOT NULL,
  subject    VARCHAR(255) NOT NULL,
  user_id    BINARY(16)   NOT NULL,
  created_at DATETIME     NOT NULL,
  PRIMARY KEY (provider, subject),
  KEY idx_upstream_identity_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

-- ── 3. 回填账号种类（可以反复执行）────────────────────────────────────
-- 只有口令 → 本地；只有第三方身份 → 第三方。两样都有、或都没有的不猜，留着 0，由第 4 步列出来。
UPDATE users SET kind = 1
 WHERE kind = 0 AND password_hash IS NOT NULL AND password_hash <> ''
   AND id NOT IN (SELECT user_id FROM identities);
UPDATE users SET kind = 2
 WHERE kind = 0 AND (password_hash IS NULL OR password_hash = '')
   AND id IN (SELECT user_id FROM identities);

-- ── 4. 核对 ──────────────────────────────────────────────────────────
SELECT kind, COUNT(*) AS accounts FROM users GROUP BY kind ORDER BY kind;
-- 种类仍然未知的：应当一行都没有；有的话逐个判断，⛔ 不批量填
SELECT LOWER(HEX(id)) AS user_id,
       (password_hash IS NOT NULL AND password_hash <> '') AS has_password,
       id IN (SELECT user_id FROM identities) AS has_identity,
       status, deleted_at IS NOT NULL AS soft_deleted
  FROM users WHERE kind = 0;

-- ── 撤回（逐条手动执行；先确认没有新版程序在运行）────────────────────────
-- ⚠️ 删掉 upstream_identities 之后，经直连上游建的账号再也登不进来（旧的那条路不认识它们）。
-- DROP TABLE upstream_identities;
-- ALTER TABLE users DROP COLUMN upstream_email_verified;
-- ALTER TABLE users DROP INDEX uk_internal_id;
-- ALTER TABLE users DROP COLUMN internal_id;
-- ALTER TABLE users DROP COLUMN kind;
