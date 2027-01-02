-- ═══════════════════════════════════════════════════════════════════
-- 考点的别名
--
-- 同一样东西有两个叫法的考点并成一个：题只挂规范名，另一个叫法的标签留着，merged_into 指向规范名。
-- 只加一列、不改数据：旧版程序照常运行。先跑本文件、再换程序、最后重新导入题库（合并由导入器做）。
-- ⚠️ 第 1 步只能执行一次。
-- ═══════════════════════════════════════════════════════════════════

-- ── 0. 执行前检查：应当是 0（1 = 已经执行过了）───────────────────────────
SELECT COUNT(*) AS already_there FROM information_schema.columns
 WHERE table_schema = DATABASE() AND table_name = 'tag' AND column_name = 'merged_into';

-- ── 1. 加列 ──────────────────────────────────────────────────────────
ALTER TABLE tag ADD COLUMN merged_into BIGINT NULL AFTER i18n;

-- ── 2. 核对：1 行，BIGINT，可空 ─────────────────────────────────────────
SELECT column_name, column_type, is_nullable FROM information_schema.columns
 WHERE table_schema = DATABASE() AND table_name = 'tag' AND column_name = 'merged_into';

-- ── 3. 重新导入之后核对：没有题挂在别名上（应当是 0）────────────────────────
-- SELECT COUNT(*) FROM question_tag qt JOIN tag t ON t.id = qt.tag_id WHERE t.merged_into IS NOT NULL;
--
-- 回退：ALTER TABLE tag DROP COLUMN merged_into;（旧版导入器重跑一遍，两个叫法就又分开）
