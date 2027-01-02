"""停用清单核对：读官方三页、在题库里找、与现有标记比。页面是存下来的片段，⛔ 不连网。"""
import io
import json
import sys
import tempfile
import unittest
from contextlib import redirect_stdout
from datetime import date
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "core"))

import lifecycle_check as check  # noqa: E402
from currency import CURRENCY_FILE, Currency, ReviewedName  # noqa: E402

FIXTURES = Path(__file__).parent / "fixtures/lifecycle"
PAGES = {p.slug: (FIXTURES / f"{p.slug}.html").read_text() for p in check.PAGES}
MAINTENANCE, SUNSET, SHUTDOWN = check.PAGES


def question(no, stem, *choices):
    return {"no": no, "stem": stem, "claims": [], "choices": [{"label": "ABCDE"[i], "body": body} for i, body in enumerate(choices)]}


def currency(items=(), reviewed=(), official=None):
    return Currency(checked_on="2030-01-01", items=tuple(items), official_names=official or {}, reviewed=tuple(reviewed))


class ReadPageTest(unittest.TestCase):
    def test_reads_every_row(self):
        entries = check.parse_page(MAINTENANCE, PAGES[MAINTENANCE.slug])
        self.assertEqual(["AWS App Runner", "AWS CloudTrail – Lake", "AWS Directory Service – Simple AD", "Amazon S3 Object Lambda"], [e.name for e in entries])
        self.assertEqual(date(2026, 3, 31), entries[0].announced)
        self.assertIsNone(entries[0].ends)
        self.assertTrue(entries[0].link.startswith("https://docs.aws.amazon.com/apprunner/"))

    def test_reads_end_dates(self):
        sunset = {e.name: e.ends for e in check.parse_page(SUNSET, PAGES[SUNSET.slug])}
        self.assertEqual(date(2027, 3, 31), sunset["Amazon RDS Custom for Oracle"])
        gone = {e.name: e.ends for e in check.parse_page(SHUTDOWN, PAGES[SHUTDOWN.slug])}
        self.assertEqual(date(2025, 7, 31), gone["Amazon Quantum Ledger Database (Amazon QLDB)"])

    def test_a_changed_page_is_an_error_not_an_empty_list(self):
        page = PAGES[SUNSET.slug]
        broken = {
            "标题换了": page.replace("Services in Sunset", "Page not found"),
            "没有表": page[: page.index("<table")],
            "表头换了": page.replace("End of Support Date", "Retires"),
            "一行都没有": page[: page.index("</thead>")] + "</thead></table>",
            "日期写法换了": page.replace("March 31, 2027", "2027/03/31"),
            "多了一张表": page + page[page.index("<table"):],
            "内容是空的": "",
        }
        for why, html in broken.items():
            with self.subTest(why), self.assertRaises(check.PageError):
                check.parse_page(SUNSET, html)


class FindNamesTest(unittest.TestCase):
    def numbers(self, official, *questions):
        return check.questions_mentioning(official, list(questions))

    def test_finds_the_name_without_the_vendor_prefix(self):
        self.assertEqual([1, 2], self.numbers("AWS App Runner", question(1, "用 App Runner部署"), question(2, "怎么部署？", "AWS App  Runner", "别的"), question(3, "MyApp Runners")))

    def test_short_names_keep_the_prefix(self):
        self.assertEqual([2], self.numbers("AWS IQ", question(1, "IQ 测验"), question(2, "在 AWS IQ 上找人")))

    def test_an_alias_in_parentheses_counts(self):
        self.assertEqual([1, 2], self.numbers("Amazon Quantum Ledger Database (Amazon QLDB)", question(1, "用 QLDB 记账"), question(2, "Quantum Ledger Database"), question(3, "Ledger")))

    def test_a_feature_needs_its_service_unless_its_name_is_telling(self):
        self.assertEqual([2], self.numbers("AWS CloudTrail – Lake", question(1, "用 Lake Formation"), question(2, "CloudTrail 的 Lake")))
        self.assertEqual([1], self.numbers("AWS Directory Service – Simple AD", question(1, "建一个 Simple AD"), question(2, "Directory Service")))


class CompareTest(unittest.TestCase):
    entries = [e for p in check.PAGES for e in check.parse_page(p, PAGES[p.slug])]
    questions = [question(1, "用 App Runner"), question(2, "QLDB 记账"), question(3, "App Runner 和 Simple AD"), question(4, "别的")]

    def test_lists_what_is_neither_marked_nor_reviewed(self):
        report = check.compare(self.entries, self.questions, currency(reviewed=[ReviewedName("AWS App Runner", (1,))]), retired_numbers={2})
        self.assertEqual([("AWS App Runner", [3]), ("AWS Directory Service – Simple AD", [3])], [(m.entry.name, m.questions) for m in report.unmarked])

    def test_a_question_marked_for_another_reason_is_settled(self):
        self.assertEqual([], check.compare(self.entries, self.questions, currency(), retired_numbers={1, 2, 3}).unmarked)

    def test_one_name_may_be_reviewed_for_several_reasons(self):
        reviewed = [ReviewedName("AWS App Runner", (1,)), ReviewedName("AWS App Runner", (3,)), ReviewedName("AWS Directory Service – Simple AD", (3,))]
        self.assertEqual([], check.compare(self.entries, self.questions, currency(reviewed=reviewed), retired_numbers={2}).unmarked)

    def test_marks_that_lag_behind_the_official_date(self):
        def item(key, stage, ended_on):
            return mock.Mock(key=key, kind="retired", stage=stage, ended_on=ended_on)
        official = {"ledger": ("Amazon Quantum Ledger Database (Amazon QLDB)",), "oracle": ("Amazon RDS Custom for Oracle",), "lambda": ("Amazon S3 Object Lambda",), "lost": ("AWS Nowhere",), "unlisted": ()}
        marks = [item("ledger", "ended", "2025-07-31"), item("oracle", "closed", None), item("lambda", "closed", None), item("lost", "ended", None), item("unlisted", "ended", None)]
        report = check.compare(self.entries, [], currency(marks, official=official), retired_numbers=set())
        self.assertEqual(["oracle", "lost"], [s.key for s in report.stale])
        marks[1] = item("oracle", "ending", "2026-12-31")
        self.assertIn("2027-03-31", check.compare(self.entries, [], currency(marks, official=official), retired_numbers=set()).stale[0].why)


class CommandTest(unittest.TestCase):
    def run_check(self, fetch, questions, doc=None):
        with tempfile.TemporaryDirectory() as tmp:
            (Path(tmp) / "enriched.json").write_text(json.dumps({"questions": questions}))
            if doc is not None:
                (Path(tmp) / CURRENCY_FILE).write_text(json.dumps(doc))
            out = io.StringIO()
            with redirect_stdout(out):
                code = check.run("demo", Path(tmp), fetch)
            left = sorted(p.name for p in Path(tmp).iterdir())
        return code, out.getvalue(), left

    def test_reports_and_changes_nothing(self):
        code, out, left = self.run_check(lambda p: PAGES[p.slug], [question(1, "用 App Runner", "好")])
        self.assertEqual(check.FOUND, code)
        self.assertIn("AWS App Runner", out)
        self.assertIn("#1", out)
        self.assertEqual(["enriched.json"], left)

    def test_nothing_new(self):
        code, out, _ = self.run_check(lambda p: PAGES[p.slug], [question(1, "别的", "好")])
        self.assertEqual(check.NOTHING_NEW, code)
        self.assertIn("4 + 2 + 3", out)  # 读到了几条：⛔ 空手而归也会说「没有」

    def test_a_page_that_cannot_be_read_is_never_nothing_new(self):
        def broken(page):
            if page is SHUTDOWN:
                raise check.PageError("取不到")
            return PAGES[page.slug]
        code, out, _ = self.run_check(broken, [question(1, "用 App Runner", "好")])
        self.assertEqual(check.COULD_NOT_CHECK, code)
        self.assertNotIn("没有新停的", out)
        self.assertIn("取不到", out)

    def test_only_looks_at_questions_that_are_imported(self):
        folded = {**question(2, "用 App Runner", "好"), "warnings": ["duplicate_of_1"]}
        code, out, _ = self.run_check(lambda p: PAGES[p.slug], [question(1, "别的", "好"), folded, question(3, "用 App Runner")])
        self.assertEqual(check.NOTHING_NEW, code, out)

    def test_an_empty_bank_is_an_error(self):
        code, out, _ = self.run_check(lambda p: PAGES[p.slug], [])
        self.assertEqual(check.COULD_NOT_CHECK, code)
        self.assertNotIn("没有新停的", out)


class FetchTest(unittest.TestCase):
    def answer(self, status=200, url=None, body=b"<h1>x</h1>"):
        response = mock.MagicMock(status=status, url=url or SUNSET.url)
        response.read.return_value = body
        response.__enter__.return_value = response
        return response

    def test_anything_but_the_page_itself_is_an_error(self):
        for why, answer in {"别的状态码": self.answer(status=202), "被带到别处": self.answer(url="https://docs.aws.amazon.com/")}.items():
            with self.subTest(why), mock.patch("urllib.request.urlopen", return_value=answer), self.assertRaises(check.PageError):
                check.fetch_page(SUNSET)
        with mock.patch("urllib.request.urlopen", side_effect=OSError("连不上")), self.assertRaises(check.PageError):
            check.fetch_page(SUNSET)

    def test_returns_the_text(self):
        with mock.patch("urllib.request.urlopen", return_value=self.answer()):
            self.assertEqual("<h1>x</h1>", check.fetch_page(SUNSET))


if __name__ == "__main__":
    unittest.main()
