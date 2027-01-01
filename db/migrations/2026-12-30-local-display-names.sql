-- ═══════════════════════════════════════════════════════════════════
-- 本地账号没起过名字的，把用户名填成名字
--
-- 登录改成只认邮箱，用户名不再显示：界面上只剩名字这一项。原来没起名字的一直显示着用户名，填进去之后看到的不变；起过名字的不动。
--
-- 只补空着的，可以反复执行。先跑本文件、再换程序：新版的「我的」只有名字这一项，没补的显示成空的。旧版程序照常运行。
-- ═══════════════════════════════════════════════════════════════════

-- ── 0. 执行前看一眼：会补几行 ─────────────────────────────────────────
SELECT COUNT(*) AS local_accounts_without_a_name
  FROM users WHERE kind = 1 AND (display_name IS NULL OR display_name = '');

-- ── 1. 补上（kind = 1 是本地账号；第三方账号的名字由上游给，⛔ 不动）─────────
UPDATE users SET display_name = username
 WHERE kind = 1 AND (display_name IS NULL OR display_name = '');

-- ── 2. 核对 ──────────────────────────────────────────────────────────
-- 应当是 0
SELECT COUNT(*) AS local_accounts_without_a_name
  FROM users WHERE kind = 1 AND (display_name IS NULL OR display_name = '');
-- 上新版之后登录不了的本地账号：登录只认验证过的邮箱。不是 0 的，换程序之前先想好怎么办
SELECT COUNT(*) AS local_accounts_that_cannot_sign_in
  FROM users WHERE kind = 1 AND deleted_at IS NULL AND NOT (email_verified = 1 AND COALESCE(email, '') <> '');

-- ── 撤回 ─────────────────────────────────────────────────────────────
-- 不用撤：旧版程序照常运行。（补过的与本人后来起的、恰好与用户名相同的分不出来）
