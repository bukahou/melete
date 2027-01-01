-- ═══════════════════════════════════════════════════════════════════
-- 邮箱的唯一约束只管验证过的
--
-- 原来 users.email 整列唯一，没验证过的地址也占着位子：替别人填了一个地址、对方还没确认，那个地址的主人就注册不了、
-- 也换不上去。改成只有验证过的唯一。
--
-- 只加一个生成列、换索引，不改已有的列：旧版程序在新结构上照常运行，所以先跑本文件、再换程序。
-- TiDB 的一条 ALTER 只做一件事，下面因此拆成多条。⚠️ 只能执行一次；中途断掉的，从断掉的那一条接着做。
-- ═══════════════════════════════════════════════════════════════════

-- ── 0. 执行前检查 ────────────────────────────────────────────────────
-- 应当是 0：已经执行过了
SELECT COUNT(*) AS already_there
  FROM information_schema.columns
 WHERE table_schema = DATABASE() AND table_name = 'users' AND column_name = 'verified_email';
-- 应当没有结果：同一个验证过的邮箱有两个账号
SELECT COUNT(*) AS accounts_sharing_one_verified_email
  FROM users WHERE email_verified = 1 AND email IS NOT NULL
 GROUP BY email HAVING COUNT(*) > 1;

-- ── 1. 先建新的约束，再去掉旧的（中间始终有一个在管）────────────────────
ALTER TABLE users ADD COLUMN verified_email VARCHAR(255) GENERATED ALWAYS AS (IF(email_verified = 1, email, NULL)) VIRTUAL;
ALTER TABLE users ADD UNIQUE KEY uk_verified_email (verified_email);
ALTER TABLE users ADD KEY idx_email (email);
ALTER TABLE users DROP KEY uk_email;

-- ── 2. 核对：应当是 uk_verified_email（0 = 唯一）与 idx_email（1）两行 ───
SELECT index_name, MAX(non_unique) AS non_unique
  FROM information_schema.statistics
 WHERE table_schema = DATABASE() AND table_name = 'users' AND index_name IN ('uk_email', 'uk_verified_email', 'idx_email')
 GROUP BY index_name;

-- ── 撤回（只在确认没有两个账号用同一个邮箱时做得了）─────────────────────
-- ALTER TABLE users ADD UNIQUE KEY uk_email (email);
-- ALTER TABLE users DROP KEY uk_verified_email;
-- ALTER TABLE users DROP COLUMN verified_email;
-- ALTER TABLE users DROP KEY idx_email;
