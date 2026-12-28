-- ═══════════════════════════════════════════════════════════════════
-- 寄信的记录：每往发信服务器交一封记一行（时间、哪种信、成没成、没成的大类），不记收件地址
--
-- 只加一张新表，不动已有的：旧版程序照常运行，所以先跑本文件、再换程序。
-- 表不在时新版也照常寄信，只是管理页的「发信」取不到。可以重复执行。
-- ═══════════════════════════════════════════════════════════════════

CREATE TABLE IF NOT EXISTS mail_deliveries (
  id       BINARY(16)  NOT NULL,   -- UUIDv7
  sent_at  DATETIME    NOT NULL,
  letter   VARCHAR(64) NOT NULL,   -- 哪种信，如 code:register、notice:email_changed
  locale   VARCHAR(16) NOT NULL,   -- 用哪种语言写的
  failure  VARCHAR(32) NULL,       -- 没寄出去的原因大类；NULL = 发信服务器收下了
  PRIMARY KEY (id),
  KEY idx_mail_sent_at (sent_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- ── 核对：应当是 5 ──────────────────────────────────────────────────
SELECT COUNT(*) AS columns_there
  FROM information_schema.columns
 WHERE table_schema = DATABASE() AND table_name = 'mail_deliveries';

-- ── 撤回 ────────────────────────────────────────────────────────────
-- DROP TABLE mail_deliveries;
