#!/usr/bin/env python3
"""
Melete 数据导入管道 — 第三段：enriched.json → 数据库

  python3 pipeline/core/load.py aws-saa-c03 [--dsn "$MELETE_DB_DSN"]

设计要点：
  · **幂等** —— 以 (bank.slug, question.external_no) 为业务键 upsert，可反复跑
  · **分批提交** —— 每批 ≤200 道，避开 TiDB 单事务 100 MB 上限
  · **不用外键** —— 关系完整性在本导入器里校验，不依赖数据库约束
  · **不假设 id 连续** —— 一律先 upsert 再回查 id 建映射

DSN 复用后端的 Go 风格格式（一处配置两处用）：
  user:password@tcp(host:3306)/melete?charset=utf8mb4&parseTime=true
"""
import argparse
import json
import os
import re
import sys
from pathlib import Path

try:
    import mysql.connector as mysql
except ImportError:
    sys.exit("✗ 需要 mysql-connector-python：pip install mysql-connector-python")

from bankmeta import bank_meta, topic_aliases, topic_field_of, use_canonical_topics
from currency import Currency, CurrencyError, load_currency
from lessons import Lessons, LessonsError, load_lessons
from paths import REPO, bank_dir, rel  # 路径解析的唯一归属地, 见该模块 docstring
from enrich import fingerprint
from explanation_errata import ExplanationErrataError, correct_explanations
from facetext import ErrataError, FacePreparer
from notes_i18n import load_translations
BATCH = 200
DSN_RE = re.compile(r"^(?P<user>[^:]+):(?P<password>.*)@tcp\((?P<host>[^:)]+):(?P<port>\d+)\)/(?P<database>[^?]+)")


def parse_go_dsn(dsn: str) -> dict:
    """把后端用的 Go DSN 解析成连接参数，让前后端共用同一个环境变量。"""
    m = DSN_RE.match(dsn)
    if not m:
        sys.exit("✗ DSN 格式应为 user:password@tcp(host:3306)/dbname?...")
    d = m.groupdict()
    d["port"] = int(d["port"])
    return d


class Loader:
    def __init__(self, conn):
        self.conn = conn
        self.cur = conn.cursor()

    def _exec(self, sql: str, rows: list) -> None:
        """分批执行，避开 TiDB 单事务上限。空列表直接跳过。"""
        for i in range(0, len(rows), BATCH):
            self.cur.executemany(sql, rows[i:i + BATCH])
            self.conn.commit()

    # ---- bank ----
    # locale 显式传入而不是从 bank 字典里取：那里存的是【素材的语言】，
    # 而库里这一列是【展示的语言】。SAP-C02 素材是英文、展示是中文译文，
    # 两者不同 —— 分工是 parse.py 记录素材事实，load.py 决定展示形态。
    def upsert_bank(self, bank: dict, meta: dict, locale: str, visibility: str) -> int:
        self.cur.execute(
            """INSERT INTO bank (slug, name, locale, kind, meta, visibility) VALUES (%s,%s,%s,%s,%s,%s)
               ON DUPLICATE KEY UPDATE name=VALUES(name), locale=VALUES(locale),
                                       kind=VALUES(kind), meta=VALUES(meta), visibility=VALUES(visibility)""",
            (bank["slug"], bank["name"], locale,
             bank.get("kind", "cert"), json.dumps(meta, ensure_ascii=False), visibility))
        self.conn.commit()
        self.cur.execute("SELECT id FROM bank WHERE slug=%s", (bank["slug"],))
        return self.cur.fetchone()[0]

    # ---- question ----
    def upsert_questions(self, bank_id: int, qs: list) -> dict:
        rows = [(bank_id, q["no"], q.get("session", ""), display_text(q)[0], q["kind"], q["pick"],
                 (q.get("enrichment") or {}).get("data_issue"),
                 json.dumps({"warnings": q.get("warnings", []),
                             **({"duplicates": q["duplicates"]} if q.get("duplicates") else {})},
                            ensure_ascii=False))
                for q in qs]
        self._exec(
            """INSERT INTO question (bank_id, external_no, session, stem, kind, pick_count, data_issue, raw)
               VALUES (%s,%s,%s,%s,%s,%s,%s,%s)
               ON DUPLICATE KEY UPDATE stem=VALUES(stem), kind=VALUES(kind),
                   pick_count=VALUES(pick_count), data_issue=VALUES(data_issue), raw=VALUES(raw)""",
            rows)
        # 不假设 id 连续，回查建映射。
        # ⚠️ 键是 (session, external_no) 而不是 external_no —— 多套卷子的题库里
        # 光凭题号不唯一（IPA 15 套各有一个 問1）。单套题库 session 是空串，行为不变。
        self.cur.execute("SELECT session, external_no, id FROM question WHERE bank_id=%s", (bank_id,))
        return {(sess, no): qid for sess, no, qid in self.cur.fetchall()}

    # ---- choice / claim / explanation ----
    def upsert_choices(self, qmap: dict, qs: list) -> int:
        rows = [(qid(qmap, q), ch["label"], display_text(q)[1][ch["label"]])
                for q in qs for ch in q["choices"]]
        self._exec("""INSERT INTO choice (question_id, label, body) VALUES (%s,%s,%s)
                      ON DUPLICATE KEY UPDATE body=VALUES(body)""", rows)
        return len(rows)

    # ---- 译文（question_i18n / choice_i18n / explanation）----
    def choice_ids(self, qmap: dict) -> dict:
        """(question_id, label) → choice.id。choice_i18n 按 choice_id 存，必须先拿到它。"""
        ids = sorted(set(qmap.values()))
        out = {}
        for i in range(0, len(ids), 500):  # ⚠️ TiDB 单事务/单语句都别喂太大
            chunk = ids[i:i + 500]
            self.cur.execute(
                f"SELECT question_id, label, id FROM choice WHERE question_id IN ({','.join(['%s'] * len(chunk))})",
                chunk)
            out.update({(q, l): c for q, l, c in self.cur.fetchall()})
        return out

    def upsert_question_i18n(self, qmap: dict, tr_items: list, locale: str) -> int:
        """
        题干译文 → question_i18n。

        ⭐ 与旧的 display_text() 路线的根本区别：那条路把译文【写进 question.stem】，
        原文就此从库里消失（SAP-C02 的英文原文正是这么丢的，只剩 enriched.json 里有）。
        这里译文另存一张表，question.stem 永远是原文 ⇒ 同一道题可以同时供多种语言。
        """
        rows, orphan = [], []
        for it in tr_items:
            key = (it.get("session", ""), it["no"])
            if key not in qmap:
                # ⚠️ 译文有、库里没有这道题。⛔ 不静默丢弃 ——
                # 它意味着有人白翻了一道题（#477 就是：0 选项，导入时被跳过）。
                # 数量对不上而没人知道原因，是最难查的一类问题。
                orphan.append(it["no"])
                continue
            if it.get("stem"):
                rows.append((qmap[key], locale, it["stem"]))
        if orphan:
            print(f"⚠ 译文里有 {len(orphan)} 题在库中不存在，已跳过："
                  f"{orphan[:8]}{' …' if len(orphan) > 8 else ''}")
            print(f"  （多半是素材缺陷题被导入时跳过了 —— 那几题的译文属于白翻，"
                  f"归属地是素材脏点清单）")
        self._exec("""INSERT INTO question_i18n (question_id, locale, stem, source)
                      VALUES (%s,%s,%s,'ai')
                      ON DUPLICATE KEY UPDATE stem=VALUES(stem)""", rows)
        return len(rows)

    def upsert_choice_i18n(self, qmap: dict, cmap: dict, tr_items: list, locale: str) -> int:
        rows = []
        for it in tr_items:
            key = (it.get("session", ""), it["no"])
            if key not in qmap:
                continue
            for label, body in (it.get("choices") or {}).items():
                cid = cmap.get((qmap[key], label))
                # ⚠️ 选项对不上就跳过，⛔ 不猜 —— 译文的 label 与库里不一致
                # 说明素材变过，那是要人看的事，不该在这里静默补一行
                if cid and body:
                    rows.append((cid, locale, body))
        self._exec("""INSERT INTO choice_i18n (choice_id, locale, body, source)
                      VALUES (%s,%s,%s,'ai')
                      ON DUPLICATE KEY UPDATE body=VALUES(body)""", rows)
        return len(rows)

    def upsert_translated_explanations(self, qmap: dict, tr_items: list, locale: str) -> int:
        """译文里的解析 → explanation(locale)。explanation 表本来就是多语言的，直接加一行。"""
        rows = [(qmap[(it.get("session", ""), it["no"])], "ai", locale, it["explanation"])
                for it in tr_items
                if (it.get("session", ""), it["no"]) in qmap and it.get("explanation")]
        self._exec("""INSERT INTO explanation (question_id, source, locale, body)
                      VALUES (%s,%s,%s,%s)
                      ON DUPLICATE KEY UPDATE body=VALUES(body)""", rows)
        return len(rows)

    # 管道拥有的主张来源。user_note 之类由用户在应用里写入的来源不在此列 —— 重导不得动它们。
    PIPELINE_SOURCES = ("bank_label", "community_vote", "ai_verdict")

    def upsert_claims(self, qmap: dict, qs: list) -> int:
        # 先清掉本次不再产出的管道主张：纯 upsert 会让上一次导入留下的行成为幽灵
        # （#125 实证：解析器判定字母主张不可信后，旧的 community_vote 行仍在库里）。
        # 只删管道来源；按 (question_id, source) 精确删，不碰用户写入的来源。
        wanted = {(qid(qmap, q), c["source"]) for q in qs for c in q["claims"]}
        qids = [qid(qmap, q) for q in qs]
        stale = []
        for i in range(0, len(qids), BATCH):
            chunk = qids[i:i + BATCH]
            self.cur.execute(
                f"SELECT question_id, source FROM answer_claim WHERE question_id IN ({','.join(['%s'] * len(chunk))})"
                f" AND source IN ({','.join(['%s'] * len(self.PIPELINE_SOURCES))})",
                chunk + list(self.PIPELINE_SOURCES))
            stale += [(qid, src) for qid, src in self.cur.fetchall() if (qid, src) not in wanted]
        if stale:
            self._exec("DELETE FROM answer_claim WHERE question_id=%s AND source=%s", stale)
            self._exec("DELETE FROM answer_claim_i18n WHERE question_id=%s AND source=%s", stale)
            print(f"  · 清理过期主张 {len(stale)} 条")

        rows = []
        for q in qs:
            for c in q["claims"]:
                meta = {k: v for k, v in c.items()
                        if k not in ("source", "answer", "confidence", "rationale")}
                rows.append((qid(qmap, q), c["source"], c["answer"], c.get("confidence"),
                             c.get("rationale"),
                             json.dumps(meta, ensure_ascii=False) if meta else None))
        self._exec("""INSERT INTO answer_claim (question_id, source, answer, confidence, rationale, meta)
                      VALUES (%s,%s,%s,%s,%s,%s)
                      ON DUPLICATE KEY UPDATE answer=VALUES(answer), confidence=VALUES(confidence),
                          rationale=VALUES(rationale), meta=VALUES(meta)""", rows)
        return len(rows)

    def upsert_explanations(self, qmap: dict, qs: list, locale: str) -> int:
        rows = [(qid(qmap, q), "ai", locale, q["enrichment"]["explanation"])
                for q in qs if q.get("enrichment", {}).get("explanation")]
        self._exec("""INSERT INTO explanation (question_id, source, locale, body)
                      VALUES (%s,%s,%s,%s)
                      ON DUPLICATE KEY UPDATE body=VALUES(body)""", rows)
        return len(rows)

    # ---- 逐项点评（choice_notes.py merge 的产物）----
    def upsert_choice_explanations(self, qmap: dict, cmap: dict, qs: list,
                                   notes: dict, locale: str) -> int:
        rows, orphan = [], []
        for q in qs:
            item = notes.get(q["no"])
            if not item:
                continue
            question_id = qid(qmap, q)
            for label, body in item["choices"].items():
                choice_id = cmap.get((question_id, label))
                if choice_id is None:
                    orphan.append(f"#{q['no']}{label}")
                else:
                    rows.append((choice_id, "ai", locale, body))
        if orphan:
            # 点评的选项在库里找不到：素材变过，点评与题面已不对应，要人看
            print(f"⚠ 逐项点评有 {len(orphan)} 条找不到对应选项，已跳过：{orphan[:8]}")
        self._exec("""INSERT INTO choice_explanation (choice_id, source, locale, body)
                      VALUES (%s,%s,%s,%s)
                      ON DUPLICATE KEY UPDATE body=VALUES(body)""", rows)
        return len(rows)

    def sync_rationale_i18n(self, qmap: dict, qs: list, notes: dict, locale: str) -> int:
        """
        译过的分歧说明 → answer_claim_i18n（AI 裁决理由的该语言版本）。
        与原文同一规则（apply_dispute_notes）：有点评的题，理由就是分歧说明；
        分歧说明为 None 的题删掉该语言的旧行，否则界面会显示一段原文里已经没有的理由。
        """
        rows, cleared = [], []
        for q in qs:
            item = notes.get(q["no"])
            if not item or not any(c["source"] == "ai_verdict" for c in q["claims"]):
                continue
            key = (qid(qmap, q), "ai_verdict", locale)
            if item["dispute"] is None:
                cleared.append(key)
            else:
                rows.append((*key, item["dispute"]))
        self._exec("DELETE FROM answer_claim_i18n WHERE question_id=%s AND source=%s AND locale=%s", cleared)
        self._exec("""INSERT INTO answer_claim_i18n (question_id, source, locale, rationale)
                      VALUES (%s,%s,%s,%s)
                      ON DUPLICATE KEY UPDATE rationale=VALUES(rationale)""", rows)
        return len(rows)

    # ---- 时效标记 ----
    def sync_currency(self, bank_id: int, qmap: dict, currency: Currency | None) -> int:
        """
        currency.json → currency_item、question_currency 与 question.retired，三处在同一个事务里换成新的。

        先清后插：从文件里去掉的标记，库里也要跟着没有。没有这个文件的题库也走一遍，清掉以前的。
        question.retired 是「算不算数」唯一的判据，由这里从 kind=retired 的条目算出，别处不写。
        多套卷子的题库里题号不唯一，标记文件没有「哪一套」，所以只认单套题库（session 为空）。
        """
        self.cur.execute("SELECT id FROM currency_item WHERE bank_id=%s", (bank_id,))
        old = [row[0] for row in self.cur.fetchall()]
        if old:
            marks = ",".join(["%s"] * len(old))
            self.cur.execute(f"DELETE FROM question_currency WHERE item_id IN ({marks})", old)
            self.cur.execute("DELETE FROM currency_item WHERE bank_id=%s", (bank_id,))
        self.cur.execute("UPDATE question SET retired=0 WHERE bank_id=%s AND retired=1", (bank_id,))

        def text(value):
            return None if value is None else json.dumps(value, ensure_ascii=False)
        links = 0
        for sort, it in enumerate(currency.items if currency else ()):
            self.cur.execute(
                """INSERT INTO currency_item (bank_id, item_key, kind, stage, closed_on, ended_on, since, name, about,
                                              replacement, exam_status, exam_name, sources, checked_on, sort)
                   VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s)""",
                (bank_id, it.key, it.kind, it.stage, it.closed_on, it.ended_on, it.since, text(it.name), text(it.about),
                 text(it.replacement), it.exam_status, it.exam_name, text(it.sources), currency.checked_on, sort))
            item_id = self.cur.lastrowid
            self.cur.executemany("INSERT INTO question_currency (question_id, item_id) VALUES (%s,%s)",
                                 [(qmap[("", no)], item_id) for no in it.questions])
            links += len(it.questions)
        retired = sorted(currency.retired_numbers) if currency else []
        if retired:
            self.cur.executemany("UPDATE question SET retired=1 WHERE id=%s", [(qmap[("", no)],) for no in retired])
        self.conn.commit()
        return links

    # ---- 课 ----
    def sync_lessons(self, bank_id: int, qmap: dict, lessons: Lessons | None) -> int:
        """
        lessons.json → lesson_task、lesson、lesson_question 与 question.featured，在同一个事务里换成新的。

        ⭐ 课按 (题库, key) 更新，⛔ 不先删后插：id 要一直是同一个，别的东西会挂在课上。
        文件里去掉的课、没有这个文件的题库的课都删掉。题号只认单套题库（session 为空），理由同 sync_currency。
        """
        def text(value):
            return json.dumps(value, ensure_ascii=False)
        listed = lessons.lessons if lessons else ()
        self.cur.execute("DELETE lq FROM lesson_question lq JOIN lesson l ON l.id = lq.lesson_id WHERE l.bank_id=%s", (bank_id,))
        self.cur.execute("DELETE FROM lesson_task WHERE bank_id=%s", (bank_id,))
        keep = [x.key for x in listed]
        self.cur.execute("DELETE FROM lesson WHERE bank_id=%s"
                         + (f" AND lesson_key NOT IN ({','.join(['%s'] * len(keep))})" if keep else ""), [bank_id, *keep])
        self.cur.execute("UPDATE question SET featured=0 WHERE bank_id=%s AND featured=1", (bank_id,))
        if lessons:
            self.cur.executemany("INSERT INTO lesson_task (bank_id, code, domain, name, sort) VALUES (%s,%s,%s,%s,%s)",
                                 [(bank_id, t.code, t.domain, text(t.name), i) for i, t in enumerate(lessons.tasks)])
            self.cur.executemany(
                """INSERT INTO lesson (bank_id, lesson_key, task_code, title, scope, services, sort) VALUES (%s,%s,%s,%s,%s,%s,%s)
                   ON DUPLICATE KEY UPDATE task_code=VALUES(task_code), title=VALUES(title), scope=VALUES(scope),
                                           services=VALUES(services), sort=VALUES(sort)""",
                [(bank_id, x.key, x.task, text(x.title), text(x.scope), text(x.services), i) for i, x in enumerate(listed)])
            self.cur.execute("SELECT lesson_key, id FROM lesson WHERE bank_id=%s", (bank_id,))
            ids = dict(self.cur.fetchall())
            links = [(qmap[("", no)], ids[key], 1) for no, key in lessons.main.items()]
            links += [(qmap[("", no)], ids[key], 0) for no, keys in lessons.related.items() for key in keys]
            self.cur.executemany("INSERT INTO lesson_question (question_id, lesson_id, is_main) VALUES (%s,%s,%s)", links)
            self.cur.executemany("UPDATE question SET featured=1 WHERE id=%s", [(qmap[("", no)],) for no in sorted(lessons.featured)])
        self.conn.commit()
        return len(lessons.main) if lessons else 0

    # ---- tag ----
    def upsert_tags(self, bank_id: int, qs: list, spec: dict) -> dict:
        """domain / service 是题库私有（bank_id=本题库），concept 全局共享（bank_id=0）。"""
        topic_field = topic_field_of(spec)
        wanted: set[tuple[int, str, str]] = set()
        for q in qs:
            e = q.get("enrichment")
            if not e:
                continue
            wanted.add((bank_id, "domain", f"domain-{e['domain']}"))
            # 「知识对象」轴统一叫 topic —— AWS 里是服务、LPIC 里是命令、Java 里是 API。
            # 富化产物里的字段名由题库 spec 自己声明（SAA/SAP 沿用 services），
            # 这样 core 不认识任何题库词汇，题库也不必为了 core 改产物。
            wanted.update((bank_id, "topic", s) for s in e[topic_field])
            # ⚠️ concepts 是可选的：题库可以声明本轮不产（IPA 2026-09-05）。
            # 判据与 enrich.py 的 wants_concepts 一致 —— 用 .get 而不是 e["concepts"]，
            # 否则「不产 concept」这个决定在导入端会崩。
            # ⭐ 这是「通用化只做了一半」的第三个现场（前两处：enrich.py 的
            # ITEM_KEYS 与校验器）—— 同一个决定要在三处分别兑现，
            # 而前两处改了、这处没改，直到真的导入才炸。
            wanted.update((0, "concept", c) for c in e.get("concepts") or [])

        names_by_locale = domain_names(spec)
        rows = []
        for bid, typ, val in sorted(wanted):
            i18n = None
            if typ == "domain":
                key = val.split("-", 1)[1]
                names = {loc: m[key] for loc, m in names_by_locale.items() if m.get(key)}
                if names:
                    i18n = json.dumps(names, ensure_ascii=False, sort_keys=True)
            rows.append((bid, typ, val, i18n))
        self._exec("""INSERT INTO tag (bank_id, type, value, i18n) VALUES (%s,%s,%s,%s)
                      ON DUPLICATE KEY UPDATE i18n=COALESCE(VALUES(i18n), i18n)""", rows)

        self.cur.execute("SELECT bank_id, type, value, id FROM tag WHERE bank_id IN (0,%s)", (bank_id,))
        return {(b, t, v): i for b, t, v, i in self.cur.fetchall()}

    def sync_topic_aliases(self, bank_id: int, aliases: dict[str, str]) -> int:
        """
        别的叫法留在标签表里，merged_into 指着规范名的那个标签：旧地址、旧的作答出处靠它找到现在的考点，检索也认得。
        规范名在这个题库里没有题的不留。返回留了几个。
        """
        self.cur.execute("SELECT value, id FROM tag WHERE bank_id = %s AND type = 'topic'", (bank_id,))
        ids = dict(self.cur.fetchall())
        rows = [(bank_id, "topic", alias, ids[name]) for alias, name in sorted(aliases.items()) if name in ids]
        self._exec("""INSERT INTO tag (bank_id, type, value, merged_into) VALUES (%s,%s,%s,%s)
                      ON DUPLICATE KEY UPDATE merged_into=VALUES(merged_into)""", rows)
        # 不再是别名的改回普通标签
        kept = [r[2] for r in rows]
        self.cur.execute("UPDATE tag SET merged_into = NULL WHERE bank_id = %s AND merged_into IS NOT NULL"
                         + (f" AND value NOT IN ({','.join(['%s'] * len(kept))})" if kept else ""), (bank_id, *kept))
        self.conn.commit()
        return len(rows)

    def link_question_tags(self, bank_id: int, qmap: dict, qs: list, tmap: dict, topic_field: str) -> int:
        """标签关联先删后插 —— 重跑富化时标签可能变少，纯 upsert 无法清理旧关联。"""
        qids = [qid(qmap, q) for q in qs if q.get("enrichment")]
        for i in range(0, len(qids), BATCH):
            chunk = qids[i:i + BATCH]
            self.cur.execute(
                f"DELETE FROM question_tag WHERE question_id IN ({','.join(['%s'] * len(chunk))})",
                chunk)
            self.conn.commit()

        rows = []
        for q in qs:
            e = q.get("enrichment")
            if not e:
                continue
            question_id = qid(qmap, q)
            # weight 2 = 主标签（考纲域），1 = 次要
            rows.append((question_id, tmap[(bank_id, "domain", f"domain-{e['domain']}")], 2))
            rows += [(question_id, tmap[(bank_id, "topic", s)], 1) for s in e[topic_field]]
            rows += [(question_id, tmap[(0, "concept", c)], 1) for c in e.get("concepts") or []]
        self._exec("""INSERT INTO question_tag (question_id, tag_id, weight) VALUES (%s,%s,%s)
                      ON DUPLICATE KEY UPDATE weight=VALUES(weight)""", rows)
        return len(rows)


def bank_visibility(spec: dict) -> str:
    """
    题库对谁可见：
      public  任何登录用户 · private 只有高级用户与 admin
    ⭐ 开发阶段定死在 spec 里，⛔ 应用里不能切换。没写 ⇒ private：忘了标时宁可普通用户看不到。
    """
    v = spec.get("visibility", "private")
    if v not in ("public", "private"):
        sys.exit(f"✗ enrich_spec.json 的 visibility 只能是 public / private，得到 {v!r}")
    return v


def domain_names(spec: dict) -> dict[str, dict]:
    """
    考纲域的各语言名字 {语言: {域编号: 名字}}：domains 的语言由 domains_locale 声明（缺省 en，
    AWS 考纲原文是英文；IPA 的原文是日文），其余语言写在 domains_<语言> 里。
    """
    out = {spec.get("domains_locale", "en"): spec.get("domains", {})}
    for k, v in spec.items():
        m = re.fullmatch(r"domains_([a-z]{2})", k)
        if m and isinstance(v, dict):
            out[m.group(1)] = v
    return out


def load_choice_notes(bank: str) -> dict | None:
    """choice_notes.json → {"locale", "complete", "items": {题号: 条目}}；没有这个文件返回 None。"""
    path = bank_dir(bank) / "choice_notes.json"
    if not path.exists():
        return None
    doc = json.loads(path.read_text(encoding="utf-8"))
    return {"locale": doc["locale"], "complete": doc.get("complete", False),
            "items": {it["no"]: it for it in doc["items"]}}


def apply_dispute_notes(qs: list, notes: dict) -> int:
    """
    有逐项点评的题，AI 裁决的 rationale 换成分歧说明（没有分歧就是 None）。
    各选项的分析已经在 choice_explanation 里，rationale 只讲为什么与题库标注或社区投票不同。
    """
    n = 0
    for q in qs:
        item = notes.get(q["no"])
        if not item:
            continue
        for c in q["claims"]:
            if c["source"] == "ai_verdict":
                c["rationale"] = item["dispute"]
                n += 1
    return n


def qid(qmap: dict, q: dict) -> int:
    """取一道题在库里的 id。

    ⚠️ 键是 (session, external_no) 而不是光凭题号 —— 多套卷子的题库里
    题号不唯一（IPA 15 套各有一个 問1）。这里是键的【唯一组成处】：
    七个调用点都走它，不各写各的元组，免得哪天加维度时漏改一处。
    """
    return qmap[(q.get("session", ""), q["no"])]


def display_text(q: dict) -> tuple[str, dict]:
    """题面的展示文本：有译文用译文，没有就用原文。

    ⚠️ 这是取题面文本的【唯一入口】—— 题干与选项必须走同一处，
    否则会出现「题干中文、选项英文」这种半吊子状态，而它不会报任何错。

    ⚠️ 这里的 `or 原文` 回退【只对没有声明 translation 的题库有效】。
    声明了的题库由 check_translations() 在导入前硬卡，缺一条就不导 ——
    静默回退会让「这个题库是中文的」悄悄变成「大部分是中文的」。
    """
    tr = (q.get("enrichment") or {}).get("translation") or {}
    tr_choices = tr.get("choices") or {}
    stem = tr.get("stem") or q["stem"]
    bodies = {ch["label"]: tr_choices.get(ch["label"]) or ch["body"] for ch in q["choices"]}
    return stem, bodies


def check_translations(qs: list) -> list[str]:
    """spec 声明了 translation 时，逐题核对译文齐备 —— 缺任何一条都拒绝导入。

    enrich.py 在【产出】那一端已有同名门禁；这里补在【落库】这一端。
    两端各卡一次的理由：产物可能是手工补过的，也可能来自旧版本 spec。
    """
    errs = []
    for q in qs:
        tr = (q.get("enrichment") or {}).get("translation") or {}
        if not (tr.get("stem") or "").strip():
            errs.append(f"#{q['no']}: 缺 translation.stem")
        tr_choices = tr.get("choices") or {}
        missing = [ch["label"] for ch in q["choices"]
                   if not (tr_choices.get(ch["label"]) or "").strip()]
        if missing:
            errs.append(f"#{q['no']}: 缺选项译文 {','.join(missing)}")
    return errs


def validate(qs: list) -> tuple[list[str], list[str]]:
    """
    关系完整性在应用层校验 —— 数据库里没有外键兜底。

    区分两类问题：
      硬错误 → 拒绝导入（数据结构本身坏了，继续下去会写脏数据）
      软错误 → 跳过该条记录并告警（题库自身的脏点，不该阻塞其余 1000 多道好题）

    「答案字母不在选项里」属于软错误：P0 解析阶段就已在 warnings 里标记过，
    是素材固有缺陷而非解析 bug。丢掉这一条 claim，题目其余部分照常可用。
    """
    hard, soft = [], []
    seen = set()
    for q in qs:
        if q["no"] in seen:
            hard.append(f"题号重复: #{q['no']}")
        seen.add(q["no"])
        if not q["choices"]:
            soft.append(f"#{q['no']}: 整题无选项，跳过")
            continue
        labels = {ch["label"] for ch in q["choices"]}
        kept = []
        # 同一题出现重复选项标签（#200 两个 B、#337/#515 两个 C）：字母不再唯一指向一个选项，
        # 题库标注与社区投票的字母都失去意义 —— 两者「不一致」很可能只是各自沿用了不同的标签口径
        # （#200 实证：BDF 与 BCE 指向同一组内容）。整题主张丢弃，避免制造假分歧。
        if any(w.startswith("duplicate_choice_label_") for w in q.get("warnings", [])):
            if q["claims"]:
                soft.append(f"#{q['no']}: 选项标签重复，{len(q['claims'])} 条字母主张全部不可信，跳过")
            q["claims"] = []
            continue
        for c in q["claims"]:
            if set(c["answer"]) - labels:
                soft.append(f"#{q['no']}: claim[{c['source']}] 答案 {c['answer']!r} 含选项外字母，跳过该条")
            elif len(c["answer"]) != q["pick"]:
                # 残缺主张（如 #302：multi 题两个来源都只解析出单字母）。
                # 失真的主张比没有主张更糟 —— 它会把「标注 vs 社区一致性」统计
                # 污染成假一致，也会误导界面上的并列展示。
                soft.append(f"#{q['no']}: claim[{c['source']}] 长度 {len(c['answer'])} ≠ 应选 {q['pick']} 项，跳过该条")
            else:
                kept.append(c)
        q["claims"] = kept
    return hard, soft


def fold_duplicates(qs: list) -> tuple[list, list[str]]:
    """
    重复题只导入正本（用户拍板 2026-09-02，方案 b）：
    解析器给后出现的题挂了 duplicate_of_N，这里把它的答案主张并入 N，然后不导入它。

    为什么并入而不是丢弃：#10≡#438 两题的题库标注互相矛盾（CE vs A），
    「题库在两处给了不同答案」本身就是一条有价值的主张 —— 与「题库说 A、社区说 B」是同一种呈现。
    并入规则（answer_claim 以 (question_id, source) 唯一）：
      正本没有这个来源      → 追加为新主张，meta.from_no 记出处
      同来源、同答案        → 什么都不做（#84≡#85 就是这种）
      同来源、答案不同      → 记进正本该主张的 meta.variants
    FSRS 上这样只剩一张卡；schema 一行不改。
    """
    by_no = {q["no"]: q for q in qs}
    dropped: set[int] = set()
    notes: list[str] = []
    for q in qs:
        target = next((int(w.rsplit("_", 1)[1]) for w in q.get("warnings", []) if w.startswith("duplicate_of_")), None)
        if target is None:
            continue
        canon = by_no.get(target)
        if canon is None or target in dropped:
            notes.append(f"#{q['no']}: 标记为 #{target} 的重复，但正本不可用，照常独立导入")
            continue
        canon.setdefault("duplicates", []).append(q["no"])
        for c in q["claims"]:
            same = next((k for k in canon["claims"] if k["source"] == c["source"]), None)
            if same is None:
                canon["claims"].append({**c, "from_no": q["no"]})
                notes.append(f"#{q['no']} → #{target}: 补入主张 {c['source']}={c['answer']}")
            elif same["answer"] != c["answer"]:
                same.setdefault("variants", []).append(
                    {"no": q["no"], "answer": c["answer"], **({"confidence": c["confidence"]} if c.get("confidence") is not None else {})})
                notes.append(f"#{q['no']} → #{target}: {c['source']} 答案不同（{c['answer']} vs {same['answer']}），记入 variants")
        dropped.add(q["no"])
        notes.append(f"#{q['no']}: 与 #{target} 完全重复，不导入")
    return [q for q in qs if q["no"] not in dropped], notes


def rewrite_meta(slug: str, meta: dict, dsn: str) -> None:
    """只更新一个已经导入过的题库的 bank.meta，并报出哪几项变了。"""
    conn = mysql.connect(**parse_go_dsn(dsn), charset="utf8mb4", autocommit=False)
    cur = conn.cursor()
    cur.execute("SELECT meta FROM bank WHERE slug=%s", (slug,))
    row = cur.fetchone()
    if row is None:
        sys.exit(f"✗ 库里没有题库 {slug}：先完整导入一次")
    old = json.loads(row[0]) if row[0] else {}
    changed = sorted(k for k in old.keys() | meta.keys() if old.get(k) != meta.get(k))
    if changed:
        cur.execute("UPDATE bank SET meta=%s WHERE slug=%s", (json.dumps(meta, ensure_ascii=False), slug))
        conn.commit()
    conn.close()
    print(f"✓ {slug}：" + (f"改了 {', '.join(changed)}" if changed else "没有要改的"))


def main() -> None:
    ap = argparse.ArgumentParser(description="把富化产物导入数据库")
    ap.add_argument("bank")
    ap.add_argument("--dsn", default=os.environ.get("MELETE_DB_DSN"),
                    help="默认取环境变量 MELETE_DB_DSN")
    ap.add_argument("--meta-only", action="store_true",
                    help="只重写题库的展示元数据（bank.meta），题目、标签与其余各列都不动。题库必须已经导入过")
    args = ap.parse_args()

    if not args.dsn:
        sys.exit("✗ 未提供 DSN。设置 MELETE_DB_DSN 或用 --dsn\n"
                 "  凭证类无默认值是有意为之 —— 忘配就失败，优于默默连错库")

    spec_path = REPO / "pipeline" / "banks" / args.bank / "enrich_spec.json"
    if args.meta_only:
        if not spec_path.exists():
            sys.exit(f"✗ 找不到 {spec_path}：元数据全部来自它")
        rewrite_meta(args.bank, bank_meta(json.loads(spec_path.read_text(encoding="utf-8")), spec_path.parent), args.dsn)
        return

    src = bank_dir(args.bank) / "enriched.json"
    if not src.exists():
        sys.exit(f"✗ 找不到 {rel(src)}\n"
                 f"  先跑：python3 pipeline/core/enrich.py merge {args.bank}")
    spec = json.loads(spec_path.read_text(encoding="utf-8")) if spec_path.exists() else {}
    meta = bank_meta(spec, spec_path.parent)

    doc = json.loads(src.read_text(encoding="utf-8"))
    qs = doc["questions"]
    aliases = topic_aliases(spec, spec_path.parent)
    renamed_topics = use_canonical_topics(qs, aliases, topic_field_of(spec))
    if renamed_topics:
        print(f"✓ 考点合并  {len(renamed_topics)} 个别名并进规范名：" + "，".join(f"{a} → {aliases[a]}（{n} 题）" for a, n in sorted(renamed_topics.items())))
    # 点评译文的指纹按素材原文算（与 notes_i18n 一致），所以要在题面整理改动 qs 之前取
    raw_fp = {q["no"]: fingerprint(q) for q in qs}

    # 题面整理（facetext.py）：断行空格 → 专有名词归一 → 勘误，只改进库的文字，enriched.json 一字不动。
    # 放在最前面：后面的校验与去重都按题号与告警走，不看正文，顺序不影响它们。
    # 勘误定位不到唯一一处就整批停下：带着对不上的勘误导入，用户会重新看到已经修过的错。
    try:
        prep = FacePreparer(spec, spec_path.parent, bank_dir(args.bank))
        face = prep.prepare(qs)
    except ErrataError as e:
        print(f"✗ 勘误表不成立（{len(e.problems)} 个问题），未写入任何数据：")
        for p in e.problems[:30]:
            print(f"    {p}")
        sys.exit(1)
    if prep.gap_repair:
        print(f"✓ 断行空格  {face.gap_questions} 题 {face.gap_fixes} 处")
    if prep.normalizer is not None:
        touched = len({n.split(" ", 1)[0] for n in face.term_notes})
        print(f"✓ 专有名词  {touched} 题 {len(face.term_notes)} 处归一（规则 {len(prep.normalizer.rules)} 条，"
              f"明细：python3 pipeline/core/termnorm.py {args.bank} --diff）")
    if prep.errata:
        print(f"✓ 勘误      {len(face.errata_log)} 条（明细：python3 pipeline/core/facetext.py {args.bank} --diff）")
    print()

    hard, soft = validate(qs)
    if hard:
        print("✗ 数据校验未通过（硬错误）：")
        for e in hard[:20]:
            print(f"    {e}")
        sys.exit(1)
    if soft:
        print(f"⚠ 题库脏点 {len(soft)} 处，已跳过相应记录，其余照常导入：")
        for e in soft:
            print(f"    {e}")
        print()

    # 整题无选项的跳过导入（无法作为学习单元），但保留在 questions.json 里可追溯
    qs = [q for q in qs if q["choices"]]

    qs, dup_notes = fold_duplicates(qs)
    if dup_notes:
        print(f"⚠ 重复题 {len(dup_notes)} 条处置（只导正本，主张并入）：")
        for e in dup_notes:
            print(f"    {e}")
        print()

    # 译文门禁 —— 放在这里而不是更早：无选项题与被折叠的重复题都不进库，
    # 不该因为它们缺译文而拦下整批。
    #
    # 展示语言：spec 声明了 translation 就用译文的语言，否则用素材语言。
    # locale 归一到主语言（zh-CN → zh），与库里既有的 explanation.locale 对齐 ——
    # 同一个库里混用 zh 和 zh-CN 会让按语言取内容的查询悄悄漏掉一半。
    tr_spec = spec.get("translation") or {}
    if tr_spec:
        tr_errs = check_translations(qs)
        if tr_errs:
            print(f"✗ 本题库声明了 translation（{tr_spec.get('locale')}），但有 {len(tr_errs)} 处缺失：")
            for e in tr_errs[:20]:
                print(f"    {e}")
            if len(tr_errs) > 20:
                print(f"    …… 另有 {len(tr_errs) - 20} 处")
            sys.exit("  ⛔ 拒绝导入 —— 缺译文不得静默回退到原文")
        display_locale = (tr_spec.get("locale") or "zh").split("-")[0]
        print(f"✓ 译文      {len(qs)} 题齐备，题面按 {display_locale} 导入"
              f"（素材语言 {doc['bank'].get('locale')}）\n")
    else:
        display_locale = doc["bank"].get("locale", "zh")

    # 理由原文（answer_claim.rationale）没有语言列，后端按 bank.locale 标注它的语言，与题干、选项同一约定。
    # AI 写的文字与题面展示语言不同时这个约定不成立：停下，⛔ 不让界面把一种语言标成另一种。
    choice_notes = load_choice_notes(args.bank)
    ai_locale = (choice_notes["locale"] if choice_notes
                 else (spec.get("explanation_locale") or doc["bank"].get("locale", "zh")).split("-")[0])
    if ai_locale != display_locale:
        sys.exit(f"✗ AI 裁决理由的语言（{ai_locale}）与题面展示语言（{display_locale}）不同 ——"
                 f" answer_claim.rationale 没有语言列，导入后会被当成 {display_locale}")
    # 点评译文带着翻译时的指纹：原文改过而译文没重做就整批停下，⛔ 不让另一种语言显示与原文说法不同的点评
    notes_tr, stale = load_translations(bank_dir(args.bank), choice_notes["items"], raw_fp) if choice_notes else ([], [])
    if stale:
        print(f"✗ 点评译文过期 {len(stale)} 条（翻译之后原文点评或题面改过），未写入任何数据：")
        for e in stale[:20]:
            print(f"    {e}")
        sys.exit("  先用 notes_i18n.py next / write 重译这些题，再 merge")

    # 各语言的译文（translated.<locale>.json，translate.py merge 的产物）：先读进来，勘误要同时套到每种语言上
    translated = [json.loads(p.read_text(encoding="utf-8")) for p in sorted(bank_dir(args.bank).glob("translated.*.json"))]

    # 解析与点评的勘误。放在译文的指纹校验之后：指纹算的是文件里的原文，勘误不改文件
    explanation_locale = (spec.get("explanation_locale") or doc["bank"].get("locale", "zh")).split("-")[0]
    explanations = {explanation_locale: {q["no"]: q["enrichment"] for q in qs if q.get("enrichment")}}
    explanations |= {tr["locale"]: {it["no"]: it for it in tr.get("items", [])}
                     for tr in translated if tr["locale"] != explanation_locale}
    notes_by_locale = {tr["locale"]: tr["items"] for tr in notes_tr}
    if choice_notes:
        notes_by_locale[choice_notes["locale"]] = choice_notes["items"]
    try:
        n_corrected = correct_explanations(bank_dir(args.bank), explanations, notes_by_locale)
        numbers = {q["no"] for q in qs}
        currency = load_currency(bank_dir(args.bank), numbers)
        lessons = load_lessons(bank_dir(args.bank), numbers, currency.retired_numbers if currency else set())
    except (ExplanationErrataError, CurrencyError, LessonsError) as e:
        what = {ExplanationErrataError: "解析勘误", CurrencyError: "时效标记", LessonsError: "课的清单"}[type(e)]
        print(f"✗ {what}不成立（{len(e.problems)} 个问题），未写入任何数据：")
        for p in e.problems[:30]:
            print(f"    {p}")
        sys.exit(1)

    conn = mysql.connect(**parse_go_dsn(args.dsn), charset="utf8mb4", autocommit=False)
    ld = Loader(conn)
    bank_id = ld.upsert_bank(doc["bank"], meta, display_locale, bank_visibility(spec))
    if choice_notes:
        apply_dispute_notes(qs, choice_notes["items"])
    qmap = ld.upsert_questions(bank_id, qs)
    n_ch = ld.upsert_choices(qmap, qs)
    n_cl = ld.upsert_claims(qmap, qs)
    n_notes = 0
    n_notes_tr = {}
    if choice_notes:
        cmap = ld.choice_ids(qmap)
        n_notes = ld.upsert_choice_explanations(qmap, cmap, qs, choice_notes["items"], choice_notes["locale"])
        for tr in notes_tr:
            if tr["locale"] == choice_notes["locale"]:
                continue
            a = ld.upsert_choice_explanations(qmap, cmap, qs, tr["items"], tr["locale"])
            b = ld.sync_rationale_i18n(qmap, qs, tr["items"], tr["locale"])
            n_notes_tr[tr["locale"]] = (len(tr["items"]), a, b, tr["complete"])
    # 解析的语言 ≠ 题库的语言：SAP-C02 题面是英文，但富化会话按学习者语言写中文解析。
    # 由 spec 声明 explanation_locale，缺省才退回题库 locale（SAA 中文题库两者相同）。
    n_ex = ld.upsert_explanations(qmap, qs, spec.get("explanation_locale") or doc["bank"].get("locale", "zh"))
    # ---- 译文：translated.<locale>.json ----
    #
    # ⚠️ 与上面 display_text() 那条【烧死译文】的老路是两回事，两者暂时并存：
    #   老路：译文覆盖 question.stem，原文从库里消失（SAP-C02 的英文就是这么丢的）
    #   新路：译文另存 question_i18n，stem 永远是原文 ⇒ 同一道题能供多种语言
    # 老路要拆，但那会把 SAP-C02 的展示语言从 zh 改成 en，是对既有题库的行为变更，
    # 单独一步做。⛔ 别在这个改动里顺手改掉。
    n_i18n = {}
    for tr_doc in translated:
        tr_locale, tr_items = tr_doc["locale"], tr_doc.get("items", [])
        if tr_locale == display_locale:
            print(f"⚠ 跳过 translated.{tr_locale}.json：它的语言与题面展示语言相同（{tr_locale}），"
                  f"存进 i18n 表没有意义")
            continue
        cmap = ld.choice_ids(qmap)
        a = ld.upsert_question_i18n(qmap, tr_items, tr_locale)
        b = ld.upsert_choice_i18n(qmap, cmap, tr_items, tr_locale)
        c = ld.upsert_translated_explanations(qmap, tr_items, tr_locale)
        n_i18n[tr_locale] = (a, b, c, tr_doc.get("complete", True))

    tmap = ld.upsert_tags(bank_id, qs, spec)
    n_aliases = ld.sync_topic_aliases(bank_id, aliases)
    topic_field = topic_field_of(spec)
    n_qt = ld.link_question_tags(bank_id, qmap, qs, tmap, topic_field)
    n_marks = ld.sync_currency(bank_id, qmap, currency)
    n_lesson_questions = ld.sync_lessons(bank_id, qmap, lessons)
    conn.close()

    n_enriched = sum(1 for q in qs if q.get("enrichment"))
    print(f"✓ 题库      {doc['bank']['slug']}  (bank_id={bank_id})")
    print(f"✓ 题目      {len(qs)}   其中已富化 {n_enriched}")
    for loc, (a, b, c, complete) in sorted(n_i18n.items()):
        flag = "" if complete else "   ⚠ 部分译文（complete=false）"
        print(f"✓ 译文 {loc}    题干 {a} · 选项 {b} · 解析 {c}{flag}")
    print(f"✓ 选项      {n_ch}")
    print(f"✓ 答案主张  {n_cl}")
    print(f"✓ 解析      {n_ex}" + (f"   勘误 {n_corrected} 处" if n_corrected else ""))
    if currency:
        print(f"✓ 时效标记  {len(currency.items)} 条 · 关联 {n_marks} · 停用 {len(currency.retired_numbers)} 题"
              f"（核对于 {currency.checked_on}）")
    if lessons:
        print(f"✓ 课        {len(lessons.lessons)} 课 · {len(lessons.tasks)} 个任务 · 归好 {n_lesson_questions} 题 · 精选 {len(lessons.featured)} 题")
    if choice_notes is None:
        print("· 逐项点评  没有 choice_notes.json，AI 裁决理由保持富化时的整段原文")
    else:
        flag = "" if choice_notes["complete"] else "   ⚠ 部分点评（complete=false），其余题保持原来的整段理由"
        print(f"✓ 逐项点评  {len(choice_notes['items'])} 题 · 选项 {n_notes}"
              f"（{choice_notes['locale']}）{flag}")
        for loc, (n_q, a, b, complete) in sorted(n_notes_tr.items()):
            flag = "" if complete else "   ⚠ 部分译文（complete=false），其余题显示原文"
            print(f"✓ 点评译文 {loc}  {n_q} 题 · 选项 {a} · 分歧说明 {b}{flag}")
    # ⚠️ 只报【本题库的】标签数。tmap 里还有全部全局 concept（bank_id=0，
    # 目前 1075 个），把它算进来会打印出「标签 1100」这种数字 ——
    # 而 IPA 只有 25 个。⛔ 一个会让人以为出了事的数字本身就是缺陷：
    # 2026-09-05 我就是被它绊了一下，回头查库才确认导入是对的。
    own = sum(1 for (bid, _, _) in tmap if bid == bank_id)
    print(f"✓ 标签      {own}   关联 {n_qt}"
          + (f"   （另引用全局 concept {len(tmap) - own} 个）" if len(tmap) > own else ""))


if __name__ == "__main__":
    main()
