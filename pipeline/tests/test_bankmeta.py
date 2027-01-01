"""bank.meta 的组装（bankmeta.py）。运行：python3 -m unittest discover -s pipeline/tests"""
import json
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "core"))

from bankmeta import bank_meta  # noqa: E402


class BankMetaTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.dir.cleanup)
        self.spec_dir = Path(self.dir.name)

    def families(self, doc: dict) -> dict:
        (self.spec_dir / "families.json").write_text(json.dumps(doc), encoding="utf-8")
        return {"topic_families": "families.json"}

    def test_short_names_come_with_families(self):
        fams = [{"name": {"zh": "甲"}, "topics": ["Long Name", "B"]}]
        meta = bank_meta(self.families({"families": fams, "short_names": {"Long Name": "LN"}}), self.spec_dir)
        self.assertEqual(meta["topicFamilies"], fams)
        self.assertEqual(meta["topicShortNames"], {"Long Name": "LN"})

    def test_short_name_of_unknown_topic_is_rejected(self):
        # 名字写错一个字，地图上就永远用不到这个短名，而且看不出来
        spec = self.families({"families": [{"name": {}, "topics": ["A"]}], "short_names": {"Aa": "a"}})
        with self.assertRaisesRegex(ValueError, "Aa"):
            bank_meta(spec, self.spec_dir)

    def test_absent_items_are_null(self):
        meta = bank_meta({"short_name": "X-1"}, self.spec_dir)
        self.assertEqual(meta["shortName"], "X-1")
        for key in ("topicFamilies", "topicTree", "topicShortNames", "passScore"):
            self.assertIsNone(meta[key], key)

    def test_enrichment_field_is_not_exposed(self):
        meta = bank_meta({"tag_types": {"topic": {"label": {"zh": "服务"}, "enrichment_field": "services"}}}, self.spec_dir)
        self.assertEqual(meta["tagTypes"], {"topic": {"label": {"zh": "服务"}}})


class RealSpecsTest(unittest.TestCase):
    """仓里每个题库的 spec 都组装得出来，而且侧栏、知识地图要用的几样都有。"""

    def test_every_bank(self):
        specs = sorted(ROOT.glob("banks/*/enrich_spec.json"))
        self.assertGreaterEqual(len(specs), 3)
        for path in specs:
            with self.subTest(bank=path.parent.name):
                meta = bank_meta(json.loads(path.read_text(encoding="utf-8")), path.parent)
                self.assertTrue(meta["shortName"])
                self.assertTrue(meta["topicFamilies"] or meta["topicTree"])
                for lang in ("zh", "ja"):
                    self.assertTrue(meta["tagTypes"]["domain"]["label"].get(lang), lang)


if __name__ == "__main__":
    unittest.main()
