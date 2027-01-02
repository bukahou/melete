-- ═══════════════════════════════════════════════════════════════════
-- 题目的时效标记
--
-- 有些题要靠 AWS 已经停用的东西才答得出，有些题面用的是旧名字。加两张表存「是什么、什么时候起、现在用什么」，
-- 加一列 question.retired 供所有统计与抽题共用一个条件。
--
-- 只加不改：旧版程序在新结构上照常运行，所以先跑本文件、再换程序、最后重新导入题库（标记由导入器写入）。
-- ⚠️ 加列那一条只能执行一次；两张表的部分可重复执行。
-- ═══════════════════════════════════════════════════════════════════

-- ── 0. 执行前检查：应当是 0（1 = 已经执行过了）───────────────────────────
SELECT COUNT(*) AS already_there
  FROM information_schema.columns
 WHERE table_schema = DATABASE() AND table_name = 'question' AND column_name = 'retired';

-- ── 1. 两张新表 ──────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS currency_item (
  id          BIGINT       NOT NULL AUTO_INCREMENT,
  bank_id     BIGINT       NOT NULL,
  item_key    VARCHAR(64)  NOT NULL,               -- 稳定标识，网址里用它
  kind        VARCHAR(16)  NOT NULL,               -- retired | renamed | superseded
  stage       VARCHAR(16)  NULL,                   -- retired 才有：closed 不收新客 | ending 定了停的日子 | ended 已停
  closed_on   DATE         NULL,                   -- 不收新客的日子
  ended_on    DATE         NULL,                   -- 停止服务的日子；已停而官方没写日子的为 NULL
  since       CHAR(7)      NULL,                   -- 改名的年月 YYYY-MM；官方没写的为 NULL
  name        JSON         NOT NULL,               -- {"zh","ja"}；改名的是旧名
  about       JSON         NULL,                   -- 停用的：它是什么；改名的：补充说明
  replacement JSON         NULL,                   -- 现在用什么；改名的是新名；停用而官方没给替代的为 NULL
  exam_status VARCHAR(16)  NULL,                   -- 考纲里：listed 点名 | parent 只点了上一级 | not_listed 没有
  exam_name   VARCHAR(128) NULL,                   -- 考纲里的写法
  sources     JSON         NOT NULL,               -- [{"url","quote"}]
  checked_on  DATE         NOT NULL,               -- 核对官方清单的日子
  sort        INT          NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_currency_item (bank_id, item_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE IF NOT EXISTS question_currency (
  question_id BIGINT NOT NULL,
  item_id     BIGINT NOT NULL,
  PRIMARY KEY (question_id, item_id),
  KEY idx_qc_item (item_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- ── 2. 题目上的那一列 ─────────────────────────────────────────────────
ALTER TABLE question ADD COLUMN retired TINYINT(1) NOT NULL DEFAULT 0 AFTER raw;

-- ── 3. 核对：应当是 3 行（question.retired 与两张表的第一列）─────────────
SELECT table_name, column_name
  FROM information_schema.columns
 WHERE table_schema = DATABASE()
   AND ((table_name = 'question' AND column_name = 'retired')
     OR (table_name IN ('currency_item', 'question_currency') AND ordinal_position = 1));

-- ── 撤回（先换回旧版程序）──────────────────────────────────────────────
-- DROP TABLE question_currency;
-- DROP TABLE currency_item;
-- ALTER TABLE question DROP COLUMN retired;
