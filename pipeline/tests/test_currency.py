"""题目时效标记：格式、题号对不对得上、展开成库里的行。运行：python3 -m unittest discover -s pipeline/tests"""
import copy
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "core"))

from currency import CURRENCY_FILE, CurrencyError, load_currency, parse_currency  # noqa: E402

NUMBERS = {1, 2, 3, 4}


def both(text):
    return {"zh": text, "ja": text}


def retired(**over):
    item = {
        "key": "tape-robot", "stage": "ending", "closedOn": "2030-01-02", "endedOn": "2031-01-02",
        "name": both("磁带机器人"), "what": both("搬磁带"), "replacement": both("自己搬"),
        "exam": {"status": "parent", "name": "Storage"}, "officialNames": ["AWS Tape Robot"],
        "questions": [{"no": 1, "uses": "答案是它"}, {"no": 3, "uses": "答案是它"}],
        "sources": [{"url": "https://example.com/tape", "quote": "no longer"}],
    }
    return {**item, **over}


def renamed(**over):
    item = {
        "key": "old-queue", "kind": "renamed", "since": "2029-04",
        "oldName": both("旧队列"), "newName": both("新队列"), "note": None, "questions": [2, 3],
        "sources": [{"url": "https://example.com/queue", "quote": "is now named"}],
    }
    return {**item, **over}


def document(retired_items=None, renamed_items=None, **over):
    doc = {"bank": "demo", "_doc": "说明", "checkedOn": "2030-02-03",
           "retired": [retired()] if retired_items is None else retired_items,
           "renamed": [renamed()] if renamed_items is None else renamed_items, "reviewed": []}
    return {**doc, **over}


class ParseCurrencyTest(unittest.TestCase):
    def problems(self, doc):
        with self.assertRaises(CurrencyError) as caught:
            parse_currency(doc, NUMBERS)
        return "\n".join(caught.exception.problems)

    def test_expands_items_in_written_order(self):
        cur = parse_currency(document(), NUMBERS)
        self.assertEqual([(i.key, i.kind, i.stage) for i in cur.items],
                         [("tape-robot", "retired", "ending"), ("old-queue", "renamed", None)])
        self.assertEqual(cur.items[0].questions, (1, 3))
        self.assertEqual(cur.items[0].about, both("搬磁带"))
        # 改名的条目：名字是旧名，替代是新名
        self.assertEqual((cur.items[1].name, cur.items[1].replacement), (both("旧队列"), both("新队列")))
        self.assertEqual(cur.checked_on, "2030-02-03")

    def test_retired_numbers_are_only_the_retired_ones(self):
        self.assertEqual(parse_currency(document(), NUMBERS).retired_numbers, {1, 3})

    def test_rejects_unknown_question_numbers(self):
        self.assertIn("#9", self.problems(document([retired(questions=[{"no": 9, "uses": "x"}])])))
        self.assertIn("#8", self.problems(document(renamed_items=[renamed(questions=[8])])))

    def test_rejects_duplicates(self):
        twice = [{"no": 1, "uses": "a"}, {"no": 1, "uses": "b"}]
        self.assertIn("重复", self.problems(document([retired(questions=twice)])))
        self.assertIn("重复", self.problems(document([retired()], [renamed(key="tape-robot")])))

    def test_stage_needs_its_date(self):
        self.assertIn("closedOn", self.problems(document([retired(stage="closed", closedOn=None, endedOn=None)])))
        self.assertIn("endedOn", self.problems(document([retired(stage="ending", endedOn=None)])))
        # 已经停了、官方没写哪天停的：允许
        parse_currency(document([retired(stage="ended", closedOn=None, endedOn=None)]), NUMBERS)

    def test_rejects_bad_entries(self):
        bad = [
            {"stage": "gone"}, {"endedOn": "2031-13-01"}, {"name": {"zh": "只有中文"}}, {"what": both(" ")},
            {"sources": []}, {"sources": [{"url": "http://example.com", "quote": "x"}]}, {"questions": []},
            {"exam": {"status": "maybe", "name": ""}}, {"key": "Bad Key"}, {"extra": 1},
        ]
        for over in bad:
            with self.subTest(over=over):
                self.problems(document([retired(**over)]))
        for over in ({"kind": "moved"}, {"since": "2029"}, {"newName": both("旧队列")}):
            with self.subTest(over=over):
                self.problems(document(renamed_items=[renamed(**over)]))

    def test_replacement_may_be_missing_but_not_half_written(self):
        item = parse_currency(document([retired(replacement=None)]), NUMBERS).items[0]
        self.assertIsNone(item.replacement)
        self.problems(document([retired(replacement={"zh": "只有中文"})]))

    def test_reports_every_problem_at_once(self):
        doc = document([retired(stage="gone", questions=[{"no": 9, "uses": "x"}])], [renamed(kind="moved")])
        self.assertEqual(len(self.problems(doc).splitlines()), 3)

    def test_reviewed_names_are_kept_and_checked(self):
        seen = {"officialName": "AWS Tape Robot", "questions": [2], "why": "只在错误选项里"}
        cur = parse_currency(document(reviewed=[seen]), NUMBERS)
        self.assertEqual([("AWS Tape Robot", (2,))], [(r.official_name, r.questions) for r in cur.reviewed])
        self.assertEqual({"tape-robot": ("AWS Tape Robot",)}, cur.official_names)
        for why, broken in {"题库里没有这些题": {**seen, "questions": [9]}, "why": {**seen, "why": ""}, "字段应为": {"officialName": "x"}}.items():
            with self.subTest(why):
                self.assertIn(why, self.problems(document(reviewed=[broken])))

    def test_does_not_change_the_document(self):
        doc = document()
        before = copy.deepcopy(doc)
        parse_currency(doc, NUMBERS)
        self.assertEqual(doc, before)


class LoadCurrencyTest(unittest.TestCase):
    def test_bank_without_the_file_has_no_marks(self):
        with tempfile.TemporaryDirectory() as d:
            self.assertIsNone(load_currency(Path(d), NUMBERS))

    def test_reads_the_file(self):
        with tempfile.TemporaryDirectory() as d:
            (Path(d) / CURRENCY_FILE).write_text(json.dumps(document(), ensure_ascii=False), encoding="utf-8")
            self.assertEqual(len(load_currency(Path(d), NUMBERS).items), 2)


if __name__ == "__main__":
    unittest.main()
