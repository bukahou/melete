"""解析与点评的勘误：中日同改、恰好一处、对不上就整批拒绝。运行：python3 -m unittest discover -s pipeline/tests"""
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "core"))

from explanation_errata import (  # noqa: E402
    ERRATA_FILE, ExplanationErrataError, apply_explanation_errata, load_explanation_errata, parse_explanation_errata,
)


def erratum(no=1, field="explanation", zh=("最多 5 个", "最多 15 个"), ja=("最大 5 個", "最大 15 個"), **over):
    item = {"no": no, "field": field, "zh": {"find": zh[0], "replace": zh[1]}, "ja": {"find": ja[0], "replace": ja[1]},
            "basis": "上限改了", "source": "https://example.com/limits"}
    return {**item, **over}


def texts():
    """套用对象：语言 → (题号, 字段) → 文字。"""
    return {
        "zh": {(1, "explanation"): "副本最多 5 个。", (1, "note:B"): "不能导出。", (1, "dispute"): "最多 5 个。"},
        "ja": {(1, "explanation"): "レプリカは最大 5 個。", (1, "note:B"): "エクスポート不可。", (1, "dispute"): "最大 5 個。"},
    }


class ParseTest(unittest.TestCase):
    def test_accepts_well_formed(self):
        self.assertEqual(len(parse_explanation_errata({"items": [erratum()]})), 1)

    def test_rejects_bad_entries(self):
        one_language = erratum()
        del one_language["ja"]
        bad = [one_language, erratum(field="stem"), erratum(field="note:"), erratum(zh=("", "x")),
               erratum(ja=("同", "同")), erratum(basis=" "), erratum(source="http://example.com"), erratum(extra=1), erratum(no="1")]
        for item in bad:
            with self.subTest(item=item), self.assertRaises(ExplanationErrataError):
                parse_explanation_errata({"items": [item]})

    def test_question_itself_can_be_the_source(self):
        parse_explanation_errata({"items": [erratum(source="题面")]})


class ApplyTest(unittest.TestCase):
    def apply(self, *items, into=None):
        into = into or texts()
        n = apply_explanation_errata(parse_explanation_errata({"items": list(items)}), into)
        return n, into

    def test_changes_both_languages(self):
        n, out = self.apply(erratum(), erratum(field="note:B", zh=("不能", "可以"), ja=("不可", "可")))
        self.assertEqual(n, 2)
        self.assertEqual(out["zh"][(1, "explanation")], "副本最多 15 个。")
        self.assertEqual(out["ja"][(1, "explanation")], "レプリカは最大 15 個。")
        self.assertEqual(out["ja"][(1, "note:B")], "エクスポート可。")

    def test_rejects_the_whole_batch_when_one_does_not_match(self):
        into = texts()
        with self.assertRaises(ExplanationErrataError) as caught:
            self.apply(erratum(), erratum(field="note:B", zh=("没有这句", "x"), ja=("不可", "可")), into=into)
        self.assertEqual(into, texts())
        self.assertIn("0 次", "\n".join(caught.exception.problems))

    def test_rejects_ambiguous_overlapping_and_unknown(self):
        twice = texts()
        twice["ja"][(1, "explanation")] = "最大 5 個。最大 5 個。"
        for items, into in (
            ([erratum()], twice),
            ([erratum(), erratum(zh=("5 个。", "6 个。"), ja=("5 個。", "6 個。"))], texts()),
            ([erratum(no=7)], texts()),
            ([erratum(field="note:Z")], texts()),
        ):
            with self.subTest(items=items), self.assertRaises(ExplanationErrataError):
                self.apply(*items, into=into)

    def test_missing_language_is_a_problem_not_a_skip(self):
        with self.assertRaises(ExplanationErrataError):
            self.apply(erratum(), into={"zh": texts()["zh"]})


class LoadTest(unittest.TestCase):
    def test_bank_without_the_file(self):
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(load_explanation_errata(Path(d)), [])

    def test_reads_the_file(self):
        with tempfile.TemporaryDirectory() as d:
            (Path(d) / ERRATA_FILE).write_text(json.dumps({"items": [erratum()]}), encoding="utf-8")
            self.assertEqual(len(load_explanation_errata(Path(d))), 1)


if __name__ == "__main__":
    unittest.main()
