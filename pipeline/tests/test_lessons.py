"""课：清单的格式、每道题恰好归一课、精选挑得对不对。运行：python3 -m unittest discover -s pipeline/tests"""
import copy
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "core"))

from lessons import LESSONS_FILE, LessonsError, load_lessons, parse_lessons  # noqa: E402

NUMBERS, RETIRED = {1, 2, 3, 4, 5}, {5}


def both(text):
    return {"zh": text, "ja": f"{text}の話"}


def lesson(key, task="1.1", **over):
    return {"key": key, "task": task, "title": both(key), "scope": both(f"{key} 的范围"), "services": ["乙"], **over}


def document(**over):
    doc = {
        "guide": {"version": "大纲 1", "url": "https://example.com/guide", "readOn": "2030-01-02"},
        "tasks": [{"code": "1.1", "domain": 1, "name": both("搬"), "official": "Move"},
                  {"code": "2.1", "domain": 2, "name": both("存"), "official": "Store"}],
        "lessons": [lesson("tape"), lesson("crate"), lesson("shelf", "2.1"), lesson("empty", "2.1")],
        "questions": [{"no": 1, "lesson": "tape", "related": ["shelf"], "basis": "搬"},
                      {"no": 2, "lesson": "tape", "related": [], "basis": "搬"},
                      {"no": 3, "lesson": "crate", "related": [], "basis": "装箱", "unsure": True},
                      {"no": 4, "lesson": "shelf", "related": ["tape", "crate"], "basis": "上架"}],
        "featured": [{"no": 1, "why": "最常考"}, {"no": 4, "why": "反过来问"}],
    }
    return {**copy.deepcopy(doc), **over}


class ParseLessonsTest(unittest.TestCase):
    def problems(self, doc):
        with self.assertRaises(LessonsError) as caught:
            parse_lessons(doc, NUMBERS, RETIRED)
        return "\n".join(caught.exception.problems)

    def questions(self, **by_no):
        """改掉某几题的写法。键写成 q1、q2…，值是 None 就去掉这一题。"""
        out = []
        for q in document()["questions"]:
            change = by_no.get(f"q{q['no']}", {})
            if change is not None:
                out.append({**q, **change})
        return document(questions=out)

    def test_keeps_written_order(self):
        got = parse_lessons(document(), NUMBERS, RETIRED)
        self.assertEqual([(t.code, t.domain) for t in got.tasks], [("1.1", 1), ("2.1", 2)])
        self.assertEqual([(x.key, x.task) for x in got.lessons], [("tape", "1.1"), ("crate", "1.1"), ("shelf", "2.1"), ("empty", "2.1")])
        self.assertEqual(got.main, {1: "tape", 2: "tape", 3: "crate", 4: "shelf"})
        self.assertEqual(got.related, {1: ("shelf",), 2: (), 3: (), 4: ("tape", "crate")})
        self.assertEqual(got.featured, frozenset({1, 4}))

    def test_every_counted_question_has_exactly_one_main_lesson(self):
        self.assertIn("没有归到课的题：#2", self.problems(self.questions(q2=None)))
        doc = document()
        doc["questions"].append({"no": 2, "lesson": "crate", "related": [], "basis": "又一次"})
        self.assertIn("归了不止一课的题：#2", self.problems(doc))

    def test_retired_and_unknown_questions_are_refused(self):
        doc = document()
        doc["questions"].append({"no": 5, "lesson": "tape", "related": [], "basis": "停用的"})
        self.assertIn("停用的题不归课：#5", self.problems(doc))
        doc = document()
        doc["questions"].append({"no": 99, "lesson": "tape", "related": [], "basis": "没有这题"})
        self.assertIn("题库里没有这些题：#99", self.problems(doc))

    def test_lessons_must_exist_and_keys_are_unique(self):
        self.assertIn("没有这一课：nowhere", self.problems(self.questions(q1={"lesson": "nowhere"})))
        self.assertIn("没有这一课：nowhere", self.problems(self.questions(q1={"related": ["nowhere"]})))
        self.assertIn("key 重复：tape", self.problems(document(lessons=[*document()["lessons"], lesson("tape", "2.1", title=both("另一个"))])))
        self.assertIn("名字重复", self.problems(document(lessons=[*document()["lessons"], lesson("tape2", "2.1", title=both("tape"))])))
        self.assertIn("没有这个任务：9.9", self.problems(document(lessons=[*document()["lessons"], lesson("far", "9.9")])))

    def test_lessons_of_one_task_stay_together(self):
        order = document()["lessons"]
        self.assertIn("次序", self.problems(document(lessons=[order[0], order[2], order[1], order[3]])))

    def test_related_is_at_most_two_others(self):
        self.assertIn("相关的课最多 2 个", self.problems(self.questions(q1={"related": ["crate", "shelf", "empty"]})))
        self.assertIn("相关的课不能是自己", self.problems(self.questions(q1={"related": ["tape"]})))
        self.assertIn("相关的课重复", self.problems(self.questions(q1={"related": ["crate", "crate"]})))

    def test_featured_come_from_the_lessons(self):
        self.assertIn("停用的题不能精选：#5", self.problems(document(featured=[{"no": 5, "why": "x"}])))
        self.assertIn("没有归到课，不能精选：#99", self.problems(document(featured=[{"no": 99, "why": "x"}])))
        self.assertIn("精选重复：#1", self.problems(document(featured=[{"no": 1, "why": "x"}, {"no": 1, "why": "y"}])))
        self.assertIn("要写为什么选它", self.problems(document(featured=[{"no": 1, "why": " "}])))

    def test_words_are_written_in_every_language(self):
        for broken in ({"title": {"zh": "只有中文"}}, {"scope": {"zh": "甲", "ja": ""}}):
            self.assertIn("两种语言", self.problems(document(lessons=[lesson("tape", **broken), *document()["lessons"][1:]])))

    def test_all_problems_are_reported_at_once(self):
        text = self.problems(self.questions(q1={"lesson": "nowhere"}, q2=None))
        self.assertIn("nowhere", text)
        self.assertIn("#2", text)


class LoadLessonsTest(unittest.TestCase):
    def test_bank_without_the_file_has_no_lessons(self):
        with tempfile.TemporaryDirectory() as d:
            self.assertIsNone(load_lessons(Path(d), NUMBERS, RETIRED))
            (Path(d) / LESSONS_FILE).write_text(json.dumps(document()), encoding="utf-8")
            self.assertEqual(len(load_lessons(Path(d), NUMBERS, RETIRED).lessons), 4)


if __name__ == "__main__":
    unittest.main()
