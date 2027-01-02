-- Melete Schema (MySQL 8 / TiDB 双兼容)
--
-- 四条纪律：无外键 · 不假设 id 连续 · 批量分批提交 · 复杂 JSON 查询放应用层
-- 原因：TiDB 的外键会静默不级联；自增 id 各节点分段发放；单事务默认 100 MB 上限。
--
-- 本文件是 pipeline（load.py）与 backend（Go）的**共同契约**，
-- 所以不放在其中任何一方目录下。

-- ============ 内容侧 ============

CREATE TABLE IF NOT EXISTS bank (
  id          BIGINT       NOT NULL AUTO_INCREMENT,
  slug        VARCHAR(64)  NOT NULL,
  name        VARCHAR(255) NOT NULL,
  description TEXT,
  locale      VARCHAR(16)  NOT NULL DEFAULT 'zh',
  kind        VARCHAR(16)  NOT NULL,               -- cert | custom
  meta        JSON,                                -- 考纲域定义等题库特有元数据
  visibility  VARCHAR(16)  NOT NULL DEFAULT 'private',  -- public | private（2026-10-08-bank-access.sql）
  created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_bank_slug (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS question (
  id          BIGINT       NOT NULL AUTO_INCREMENT,
  bank_id     BIGINT       NOT NULL,
  external_no INT          NOT NULL,               -- 原题号，用于溯源
  -- session 是「哪一套卷子」。IPA IT パスポート 一个题库有 15 套公开问题，
  -- 各自从 問1 数起 —— 没有它，15 套一起导会撞唯一键。
  -- ⚠️ NOT NULL DEFAULT ''：MySQL 的 UNIQUE 把多个 NULL 视为互不相同，
  -- 可空列进唯一键等于放弃去重。单套题库（SAA/SAP）留空串。
  session     VARCHAR(16)  NOT NULL DEFAULT '',
  stem        TEXT         NOT NULL,
  kind        VARCHAR(16)  NOT NULL,               -- single | multi
  pick_count  TINYINT      NOT NULL DEFAULT 1,
  data_issue  TEXT,                                -- 题目本身有缺陷时的说明，正常为 NULL
  raw         JSON,                                -- 原始抽取结果 + warnings，可追溯
  -- 要靠已经停用的东西才答得出：缺省不练，也不进任何题数、正确率与预计。由导入器从 currency_item 算出
  retired     TINYINT(1)   NOT NULL DEFAULT 0,
  featured    TINYINT(1)   NOT NULL DEFAULT 0,      -- 精选：只想练一部分时先练这些（lessons.json 导入）
  created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_q_bank_no (bank_id, session, external_no),
  KEY idx_q_bank (bank_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS choice (
  id          BIGINT      NOT NULL AUTO_INCREMENT,
  question_id BIGINT      NOT NULL,
  label       CHAR(1)     NOT NULL,                -- A-F
  body        TEXT        NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_choice (question_id, label)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ★ 核心设计：答案是一组带来源的主张，不是单一字段。
--   884 道有对照数据的题里 38% 存在题库标注与社区投票不一致，
--   单字段会把这个分歧掩盖掉 —— 而分歧本身是最好的学习材料。
CREATE TABLE IF NOT EXISTS answer_claim (
  id          BIGINT      NOT NULL AUTO_INCREMENT,
  question_id BIGINT      NOT NULL,
  source      VARCHAR(32) NOT NULL,   -- bank_label | community_vote | ai_verdict | user_note
  answer      VARCHAR(8)  NOT NULL,   -- 排序后的字母集合，如 "AB"
  confidence  SMALLINT,               -- 0-100，无则 NULL
  rationale   TEXT,                   -- 为什么；AI 裁决必填
  meta        JSON,                   -- 如投票分布 {"A":80,"C":20}
  created_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_claim (question_id, source),
  KEY idx_claim_q (question_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 完整解析。与 answer_claim 同构（多来源 + 多语言）：
--   · rationale 是「为什么选它」的论证，绑定到某一条答案主张
--   · explanation 是「面向学习者的完整讲解」，绑定到题目本身
-- 两者职责不同，且解析同样会有多个来源（AI / 用户笔记 / 将来的官方解析）。
CREATE TABLE IF NOT EXISTS explanation (
  id          BIGINT      NOT NULL AUTO_INCREMENT,
  question_id BIGINT      NOT NULL,
  source      VARCHAR(32) NOT NULL,   -- ai | editor | user
  locale      VARCHAR(16) NOT NULL DEFAULT 'zh',
  body        MEDIUMTEXT  NOT NULL,
  created_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_expl (question_id, source, locale),
  KEY idx_expl_q (question_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 题干与选项的译文（2026-09-08）。
--
-- ⭐ question.stem / choice.body 保持为【源语言】，译文只进这两张表。
-- 此前语言是在导入时烧死的（load.py 用 translation.stem 顶替 stem），
-- 于是同一道题无法同时提供两种语言 —— SAP-C02 的英文原文因此在库里已不存在。
--
-- 形状照抄上面的 explanation（它早就是 (question_id, source, locale) 的多语言表）。
-- ⛔ 不用 JSON 列存译文：加一种语言不该改表，且「复杂 JSON 查询放应用层」是本项目的 TiDB 纪律。
--
-- 取某 locale 时：先查这里，没有就回退源语言，并把「这是回退」告诉界面 ——
-- ⛔ 不静默回退，与「答案主张并列展示」同一条哲学：把状况摆出来。
CREATE TABLE IF NOT EXISTS question_i18n (
  question_id BIGINT      NOT NULL,
  locale      VARCHAR(16) NOT NULL,
  stem        TEXT        NOT NULL,
  -- 与 explanation.source 同一套取值（ai | editor | user）——
  -- ⭐ 留着它是为了将来「AI 译文被人工订正过」时能区分，而不是事后加列。
  source      VARCHAR(32) NOT NULL DEFAULT 'ai',
  created_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (question_id, locale)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS choice_i18n (
  choice_id  BIGINT      NOT NULL,
  locale     VARCHAR(16) NOT NULL,
  body       TEXT        NOT NULL,
  source     VARCHAR(32) NOT NULL DEFAULT 'ai',
  created_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (choice_id, locale),
  KEY idx_choice_i18n_locale (locale)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 逐个选项的点评：这个选项为什么对、为什么错。
-- 与 explanation 同构（多来源 + 多语言），只是挂在选项上。对错不在这里存 ——
-- 由 answer_claim 的裁决决定，这里只放原因。
CREATE TABLE IF NOT EXISTS choice_explanation (
  choice_id  BIGINT      NOT NULL,
  source     VARCHAR(32) NOT NULL,   -- ai | editor | user
  locale     VARCHAR(16) NOT NULL,
  body       TEXT        NOT NULL,
  created_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (choice_id, source, locale)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 答案主张理由的其他语言版本。原文在 answer_claim.rationale（语言 = bank.locale，与题干、选项同一约定），
-- 这里只放译文，按 (question_id, source) 对应 answer_claim 的唯一键；主张被清理时导入器一并删掉译文。
CREATE TABLE IF NOT EXISTS answer_claim_i18n (
  question_id BIGINT      NOT NULL,
  source      VARCHAR(32) NOT NULL,   -- 与 answer_claim.source 相同
  locale      VARCHAR(16) NOT NULL,
  rationale   TEXT        NOT NULL,
  created_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (question_id, source, locale)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 通用 (type, value) 结构，不硬编码 AWS。
-- bank_id = 0 表示全局标签（concept 类，跨题库共享并链到知识条目）
--
-- ⚠️ 为什么用 0 而不是 NULL：MySQL 的 UNIQUE 索引把多个 NULL 视为互不相同，
--    若 bank_id 可空，uk_tag 对全局标签就完全不生效 —— 重跑导入会插出重复的
--    concept 标签，且并发下无法靠 SELECT-then-INSERT 兜住竞态。
--    用哨兵值 0 让唯一约束真正生效，MySQL 与 TiDB 行为也一致。
CREATE TABLE IF NOT EXISTS tag (
  id      BIGINT       NOT NULL AUTO_INCREMENT,
  bank_id BIGINT       NOT NULL DEFAULT 0,
  type    VARCHAR(16)  NOT NULL,      -- domain | topic | concept（角色；显示名在 bank.meta.tagTypes）
  value   VARCHAR(128) NOT NULL,      -- 'domain-3' | 'S3' | 'cache-cdn'
  i18n    JSON,                       -- {"zh":"高性能架构","ja":"高パフォーマンス設計"}
  -- 同一样东西的另一个叫法：指着规范名的那个标签（同题库）。题只挂在规范名上；
  -- 这一行留着，旧地址与旧的作答出处靠它找到现在的考点，检索也认得。NULL = 就是规范名
  merged_into BIGINT,
  PRIMARY KEY (id),
  UNIQUE KEY uk_tag (bank_id, type, value),
  KEY idx_tag_type (type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS question_tag (
  question_id BIGINT  NOT NULL,
  tag_id      BIGINT  NOT NULL,
  weight      TINYINT NOT NULL DEFAULT 1,   -- 主标签 2 / 次要 1
  PRIMARY KEY (question_id, tag_id),
  KEY idx_qt_tag (tag_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 题目的时效：停用了的东西（kind=retired）与改了名字的东西（renamed 只换名字 · superseded 有了推荐的新做法）。
-- 内容来自题库数据目录的 currency.json，导入时整份重写。见 migrations/2027-01-02-question-currency.sql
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

-- 用语集（P9 第 6 步）：一个题库一套术语；term_question = 出题历史。见 migrations/2026-10-08-glossary.sql
CREATE TABLE IF NOT EXISTS term (
  id          BIGINT        NOT NULL AUTO_INCREMENT,
  bank_id     BIGINT        NOT NULL,
  slug        VARCHAR(191)  NOT NULL,               -- 正式名称（AWS 官方英文名 / IPA 日文标准用语）
  names       JSON          NOT NULL,               -- {"zh","ja"}（IPA 只有 ja）
  reading     VARCHAR(191)  NULL,                   -- 读音（IPA 平假名）
  definition  JSON          NOT NULL,               -- {"zh","ja"} 一两句通用释义
  category    VARCHAR(128)  NOT NULL DEFAULT '',    -- 分组 = 知识对象轴（AWS 服务 / IPA 中分類）
  is_lead     BOOLEAN       NOT NULL DEFAULT FALSE,  -- 分类的主条目（2026-10-08-term-lead.sql）
  search_text VARCHAR(1024) NOT NULL DEFAULT '',    -- 检索用小写拼接，⛔ 不在 SQL 里拆 JSON
  created_at  DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at  DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_term_bank_slug (bank_id, slug),
  KEY idx_term_bank_category (bank_id, category)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE IF NOT EXISTS term_question (
  term_id     BIGINT NOT NULL,
  question_id BIGINT NOT NULL,
  PRIMARY KEY (term_id, question_id),
  KEY idx_tq_question (question_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- 课：把题库按考纲的任务切成一课一课（lessons.json 导入）。⛔ 和 tag.type='topic' 不是一回事：
-- 那是题目上的服务标签，一课讲的是一件要学会的事，常常跨几个服务。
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

CREATE TABLE IF NOT EXISTS article (               -- atlantis 迁入（P5）
  id          BIGINT       NOT NULL AUTO_INCREMENT,
  path        VARCHAR(255) NOT NULL,
  locale      VARCHAR(16)  NOT NULL,
  title       VARCHAR(255) NOT NULL,
  description TEXT,
  sections    JSON         NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_article (path, locale)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS article_tag (
  article_id BIGINT NOT NULL,
  tag_id     BIGINT NOT NULL,
  PRIMARY KEY (article_id, tag_id),
  KEY idx_at_tag (tag_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- ============ 学习侧 ============

-- 账号：本地密码与 Akasha 联邦两种登录方式归到同一行。
-- Akasha 按其 2026-08-09 定案不做密码认证，密码账号体系归各接入应用自持 ——
-- 与 geass-v3 同模式。akasha_sub / username 均可空（至少有其一），
-- 此处的 NULL 语义与 tag.bank_id 不同：多个 NULL 合法（未绑定该方式），
-- 唯一约束只需管住非空值，MySQL 行为恰好如此。
CREATE TABLE IF NOT EXISTS account (
  id            BIGINT       NOT NULL AUTO_INCREMENT,
  akasha_sub    VARCHAR(128) NULL,           -- Akasha OIDC 的 sub；未绑定为 NULL
  username      VARCHAR(64)  NULL,           -- 本地密码登录名；未启用为 NULL
  password_hash VARCHAR(255) NULL,           -- bcrypt；无密码账号为 NULL
  display       VARCHAR(128),
  created_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_account_sub (akasha_sub),
  UNIQUE KEY uk_account_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 会话（refresh token 的载体）。
--
-- **refresh 不做成 JWT，而是落库为一行**。理由是 JWT 一旦签出就无法撤回，
-- 而 refresh 的生命周期以月计 —— 必须能吊销（登出、换设备、密码泄漏）。
-- 吊销 = 把 is_valid 置 0，不需要黑名单机制。
--
-- access token 反过来是纯 JWT、不落库：TTL 只有 1 小时，撤回的代价
-- 由「最多再活 1 小时」兜住，换来验签不查库。
CREATE TABLE IF NOT EXISTS account_session (
  id            BIGINT       NOT NULL AUTO_INCREMENT,
  account_id    BIGINT       NOT NULL,
  -- 只存 refresh token 的 SHA-256，不存原文：库被读走也无法直接冒用
  token_hash    CHAR(64)     NOT NULL,
  device_info   VARCHAR(255),                -- User-Agent 摘要，用于「我的登录设备」
  expires_at    DATETIME     NOT NULL,
  is_valid      TINYINT(1)   NOT NULL DEFAULT 1,
  created_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_active_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_session_token (token_hash),
  KEY idx_session_account (account_id, is_valid),
  KEY idx_session_expires (expires_at)        -- 过期清理用
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS card (                  -- FSRS 状态，一个用户 × 一道题
  user_id     BINARY(16) NOT NULL,
  question_id BIGINT    NOT NULL,
  state       TINYINT   NOT NULL DEFAULT 0,  -- 0 new / 1 learning / 2 review / 3 relearning
  due         DATETIME  NOT NULL,
  stability   DOUBLE    NOT NULL DEFAULT 0,
  difficulty  DOUBLE    NOT NULL DEFAULT 0,
  reps        INT       NOT NULL DEFAULT 0,
  lapses      INT       NOT NULL DEFAULT 0,
  last_review DATETIME,
  PRIMARY KEY (user_id, question_id),
  KEY idx_card_due (user_id, due)          -- 「今天该复习什么」的主查询
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS attempt (
  id          BIGINT     NOT NULL AUTO_INCREMENT,
  user_id     BINARY(16) NOT NULL,
  question_id BIGINT     NOT NULL,
  chosen      VARCHAR(8) NOT NULL,
  correct     TINYINT(1) NOT NULL,
  duration_ms INT,
  rating      TINYINT,                        -- FSRS 1-4
  -- 这次作答的出处：{"mode":"tag","tagId":44} / {"mode":"wrong"} / {"mode":"unseen"}。
  -- 这是 attempt 上唯一「从事实推不出来」的信息：做了 27 道带 EC2 标签的题，
  -- 看不出是「EC2 专项」里做的还是顺序刷时撞上的。其余一切状态（错题 / 不确定 /
  -- 没做过 / 顺序断点 / 专项进度）都是对 attempt 的查询，不落库。
  context     JSON,
  created_at  DATETIME   NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_attempt_user_q (user_id, question_id),
  KEY idx_attempt_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 收藏（P9）：用户 × 题目两态，取消 = DELETE。⛔ 无 bank_id，经 question 推得出。
CREATE TABLE IF NOT EXISTS bookmark (
  user_id     BINARY(16) NOT NULL,
  question_id BIGINT     NOT NULL,
  created_at  DATETIME   NOT NULL,
  PRIMARY KEY (user_id, question_id),
  KEY idx_bookmark_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- ═══════════════════════════════════════════════════════════════════
-- 账号与登录
--
-- 本段显式钉死 COLLATE，上方的旧表没有：给存量表改排序规则是一次影响数据的 DDL，不属于建表这一步。
-- ═══════════════════════════════════════════════════════════════════

-- ── users（⛔ 无 role）────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS users (
  id                   BINARY(16)    NOT NULL,   -- UUIDv7（时间有序，避免 v4 的页分裂）
  username             VARCHAR(64)   NOT NULL,   -- 内部的唯一值，建号时由后端生成；⛔ 不显示、不能登录
  status               TINYINT       NOT NULL,   -- 1 active / 2 inactive / 3 banned
  created_at           DATETIME      NOT NULL,
  updated_at           DATETIME      NOT NULL,
  password_hash        VARCHAR(255)  NULL,       -- NULL = 纯 OIDC 账号
  password_changed_at  DATETIME      NULL,       -- ⭐ 吊销判定用它，不是逐条删 session
  email                VARCHAR(255)  NULL,       -- 邮箱 + 密码账号登录用的邮箱；没验证过的（见下一列）不能用来登录与找回，验证过的不能再换
  email_verified       TINYINT(1)    NOT NULL DEFAULT 0,
  upstream_email       VARCHAR(255)  NULL,       -- ⛔ 永不自动提升为 email，即使字面相同
  -- 名字，界面上只显示它，可以重复。本地账号必填，本人能改；第三方账号每次登录照上游的刷新
  display_name         VARCHAR(128)  NULL,
  avatar_url           VARCHAR(500)  NULL,
  locale               VARCHAR(16)   NULL,
  last_login_at        DATETIME      NULL,
  last_login_ip        VARBINARY(16) NULL,       -- ⚠️ 必须是解析后的可信 IP
  deleted_at           DATETIME      NULL,
  current_bank_id      BIGINT        NULL,       -- P9：首页显示哪个题库。NULL = 没选过（⛔ 不给默认值）
  practice_featured    TINYINT(1)    NOT NULL DEFAULT 0,   -- 练题只练精选（跟着账号走，同上一列）
  -- 账号种类：0 未知 / 1 本地（邮箱 + 密码）/ 2 第三方。建号时写下，之后不变。
  -- ⛔ 零值是「未知」，不属于任何一种：漏写种类的账号经身份内核登不进来，而不是被当成某一种。
  kind                 TINYINT       NOT NULL DEFAULT 0,
  -- 第三方账号的稳定键，由身份内核在建号时给出。没有就存 NULL，⛔ 不存空串（会撞唯一约束）；不外泄、不进日志
  internal_id          VARCHAR(64)   CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,
  -- 上游说这个邮箱验证过没有。⛔ 与 email_verified 无关：那是用户向本应用证明过的
  upstream_email_verified TINYINT(1) NOT NULL DEFAULT 0,
  -- 下次登录要先改口令。只对本地账号有意义，由身份内核读写
  must_change          TINYINT(1)    NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  UNIQUE KEY uk_username (username),
  -- 🔴 安全相关：一个【验证过的】邮箱只能属于一个账号 —— 两个账号验证同一个地址，找回密码会改到错误的那个。
  --    没验证过的不受约束：它没被证明属于谁，⛔ 不能因此占住别人的地址。唯一约束因此建在下面这个生成列上
  --    （没验证的是 NULL，NULL 之间不冲突）；TiDB 的表达式索引不收 IF，所以不写成函数索引。
  verified_email       VARCHAR(255)  GENERATED ALWAYS AS (IF(email_verified = 1, email, NULL)) VIRTUAL,
  UNIQUE KEY uk_verified_email (verified_email),
  KEY idx_email (email),
  UNIQUE KEY uk_internal_id (internal_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- ── user_sessions ─────────────────────────────────────────────────
-- ⭐ refresh 存 BINARY(32) 原始摘要，不再 hex 化：模块的 SessionStore 收 []byte，
--    少一次编码 = 少一处两边不一致的可能。
CREATE TABLE IF NOT EXISTS user_sessions (
  id             BINARY(16)    NOT NULL,
  user_id        BINARY(16)    NOT NULL,
  refresh_hash   BINARY(32)    NOT NULL,
  -- ⭐ 上一个 refresh 的摘要 —— Rotate 要靠它区分「重放」与「来历不明」，
  --    而两者的处置相反（吊销该用户全部会话 vs 只拒绝这一次）。
  prev_refresh_hash BINARY(32) NULL,
  device_info    VARCHAR(255)  NULL,
  client_ip      VARBINARY(45) NULL,   -- 文本形式，IPv6 最长 45 字符；⛔ 不得是 XFF 整条链（那是客户端可伪造的）
  created_at     DATETIME      NOT NULL,
  last_active_at DATETIME      NOT NULL,
  expires_at     DATETIME      NOT NULL,
  -- ⭐ 用 revoked_at 而不是 is_valid：时间点比布尔多一份审计信息，
  --    「什么时候被吊销的」在排查会话异常时是关键线索。
  revoked_at     DATETIME      NULL,
  -- 这条会话是哪一刻、经哪里认证的：敏感操作要「不久前认证过」时看它，续期不改它。
  -- NULL = 不知道（加列之前就有的会话），等于要先再认证一次
  authenticated_at DATETIME    NULL,
  upstream       VARCHAR(32)   NULL,   -- 经哪个上游登录，如 'google'；NULL = 邮箱 + 密码，或不知道
  PRIMARY KEY (id),
  UNIQUE KEY uk_refresh (refresh_hash),
  KEY idx_prev_refresh (prev_refresh_hash),
  KEY idx_user_live (user_id, revoked_at),
  KEY idx_expires (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- ── user_permissions（§22.4 方案 B：无角色层）──────────────────────
-- ⚠️ melete 初始权限集为空，表照建（用户裁决 ④）：
--    DDL 是三家共享模板，建了将来加权限零改表；不建则验收覆盖不到 §22.4。
-- ⭐ 2026-10-08 起有 granted_by：三档用户的升降级由 admin 在 web 上做，要记是谁做的（P9 #27）。
-- ⚠️ 直接写库给一个邮箱 + 密码的账号 user:manage 时，把他待用的设定码一并删掉：先写权限，再
--    DELETE FROM idp_local_codes WHERE purpose = 'setup_password' AND subject = '<账号编号，带连字符的写法>';
--    拿着设定码的人能设那个账号的密码。应用里给不了别人这个权限。
CREATE TABLE IF NOT EXISTS user_permissions (
  user_id     BINARY(16)  NOT NULL,
  permission  VARCHAR(64) NOT NULL,   -- <资源>:<动作>，或单个 *
  granted_at  DATETIME    NOT NULL,
  expires_at  DATETIME    NULL,       -- 留列（VIP 天然有期限），逻辑可后做
  granted_by  BINARY(16)  NULL,       -- 哪个 admin 授予；超级用户直接写库时为空（2026-10-08-bank-access.sql）
  PRIMARY KEY (user_id, permission),
  KEY idx_permission (permission)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- ── identities（联邦身份，替代 account.akasha_sub）──────────────────
-- 用户裁决 ① = (b)：OIDC 的编排（找或建 → 发会话）一字不动，只换存储表。
-- ⭐ 形状照 geass-v3 的 LoginWithIdentity（work 实测确认，阶段 A 已被用户接受）。
-- ⛔ 查不到 identity 就直接建新账号，⛔ 不按邮箱找已有账号 ——
--    自动按邮箱认亲等于把安全责任委托给上游。
CREATE TABLE IF NOT EXISTS identities (
  provider   VARCHAR(32)  NOT NULL,   -- 'akasha'
  subject    VARCHAR(128) NOT NULL,   -- pairwise sub
  user_id    BINARY(16)   NOT NULL,
  created_at DATETIME     NOT NULL,
  PRIMARY KEY (provider, subject),
  KEY idx_identity_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- ── upstream_identities（直连上游的身份：上游 + 上游编号 → 账号）──────
-- 身份内核按这张表找人；上面那张 identities 只给「经 akasha 登录」那条路用。
-- ⭐ 为什么不共用一张：内核要求 (provider, subject) 按字节比较 —— 大小写、重音、全半角不同就是另一个人，
--    而 identities 的排序规则不分大小写，TiDB 又不能改主键列的排序规则。
-- ⭐ 一个账号在两张表里都有行时，两条路进的是同一个账号。
CREATE TABLE IF NOT EXISTS upstream_identities (
  provider   VARCHAR(32)  NOT NULL,   -- 上游的名字，如 'google'
  subject    VARCHAR(255) NOT NULL,   -- 上游给这个人的编号
  user_id    BINARY(16)   NOT NULL,
  created_at DATETIME     NOT NULL,
  PRIMARY KEY (provider, subject),
  KEY idx_upstream_identity_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

-- ── mail_deliveries（寄信的记录）──────────────────────────────────
-- 每往发信服务器交一封记一行，给管理员看发信好不好。信在回答之后才寄，页面上看不出没寄出去。
-- ⛔ 不记收件地址与信的内容。保留多久、最多多少行见 internal/maillog，每小时清一次。
CREATE TABLE IF NOT EXISTS mail_deliveries (
  id       BINARY(16)  NOT NULL,   -- UUIDv7
  sent_at  DATETIME    NOT NULL,
  letter   VARCHAR(64) NOT NULL,   -- 哪种信，如 code:register、notice:email_changed
  locale   VARCHAR(16) NOT NULL,   -- 用哪种语言写的
  failure  VARCHAR(32) NULL,       -- 没寄出去的原因大类；NULL = 发信服务器收下了
  PRIMARY KEY (id),
  KEY idx_mail_sent_at (sent_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- ── 身份内核（akasha pkg/idp/localaccount）的表 ────────────────────
-- 登录失败与发码的计数、验证码、流程状态、吊销纪元。
--
-- ⛔ 下面的语句由内核给出，一个字都不能改：测试逐条比对，启动时核对版本，不够就起不来。
--    内核升级要改表时，把它新给的那一步追加在后面，并另写一份迁移。
-- 其中口令表与会话表本应用不用（口令在 users，会话在 user_sessions），但它们属于同一步，照建。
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
