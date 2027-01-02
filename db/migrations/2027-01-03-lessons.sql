-- ═══════════════════════════════════════════════════════════════════
-- 课与精选
--
-- 把题库按考纲的任务切成一课一课，每道题归到一课；再从里面挑出精选，账号可以选「只练精选」。
-- 加三张表，question 与 users 各加一列。
--
-- 只加不改：旧版程序在新结构上照常运行，所以先跑本文件、再换程序、最后重新导入题库（课与精选由导入器写入）。
-- ⚠️ 加列那两条只能执行一次；三张表的部分可重复执行。
-- ═══════════════════════════════════════════════════════════════════

-- ── 0. 执行前检查：应当是 0（2 = 已经执行过了）───────────────────────────
SELECT COUNT(*) AS already_there
  FROM information_schema.columns
 WHERE table_schema = DATABASE()
   AND ((table_name = 'question' AND column_name = 'featured') OR (table_name = 'users' AND column_name = 'practice_featured'));

-- ── 1. 三张新表 ──────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS lesson_task (           -- 考纲的任务
  bank_id     BIGINT       NOT NULL,
  code        VARCHAR(16)  NOT NULL,               -- 考纲里的编号，如 1.1
  domain      INT          NOT NULL,               -- 它所在的考纲域，对应 tag 的 domain-<n>
  name        JSON         NOT NULL,               -- {"zh","ja"}
  sort        INT          NOT NULL,
  PRIMARY KEY (bank_id, code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE IF NOT EXISTS lesson (
  id          BIGINT       NOT NULL AUTO_INCREMENT,-- 重新导入也不变：别的东西会挂在课上
  bank_id     BIGINT       NOT NULL,
  lesson_key  VARCHAR(64)  NOT NULL,               -- 稳定标识，地址与作答出处里用它
  task_code   VARCHAR(16)  NOT NULL,
  title       JSON         NOT NULL,               -- {"zh","ja"}
  scope       JSON         NOT NULL,               -- {"zh","ja"}，这一课管什么、不管什么
  services    JSON         NOT NULL,               -- ["S3", …]，考点标签的写法
  sort        INT          NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_lesson (bank_id, lesson_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE IF NOT EXISTS lesson_question (
  question_id BIGINT       NOT NULL,
  lesson_id   BIGINT       NOT NULL,
  is_main     TINYINT(1)   NOT NULL,               -- 1 = 归这一课，一道题恰好一行；0 = 只是沾边
  PRIMARY KEY (question_id, lesson_id),
  KEY idx_lq_lesson (lesson_id, is_main)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- ── 2. 两个新列 ──────────────────────────────────────────────────────
ALTER TABLE question ADD COLUMN featured TINYINT(1) NOT NULL DEFAULT 0 AFTER retired;
ALTER TABLE users ADD COLUMN practice_featured TINYINT(1) NOT NULL DEFAULT 0 AFTER current_bank_id;

-- ── 3. 核对：应当是 5 行（两个新列与三张表的第一列）─────────────────────
SELECT table_name, column_name
  FROM information_schema.columns
 WHERE table_schema = DATABASE()
   AND ((table_name = 'question' AND column_name = 'featured')
     OR (table_name = 'users' AND column_name = 'practice_featured')
     OR (table_name IN ('lesson_task', 'lesson', 'lesson_question') AND ordinal_position = 1));

-- ── 撤回（先换回旧版程序）──────────────────────────────────────────────
-- DROP TABLE lesson_question;
-- DROP TABLE lesson;
-- DROP TABLE lesson_task;
-- ALTER TABLE users DROP COLUMN practice_featured;
-- ALTER TABLE question DROP COLUMN featured;
