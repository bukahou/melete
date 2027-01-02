"""bank.meta 的组装（bankmeta.py）。运行：python3 -m unittest discover -s pipeline/tests"""
import json
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "core"))

from bankmeta import SUMMARY_LOCALES, bank_meta, cover_seed, spec_topics  # noqa: E402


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
        for key in ("topicFamilies", "topicTree", "topicShortNames", "topicCovers", "topicSummaries", "passScore"):
            self.assertIsNone(meta[key], key)

    def test_enrichment_field_is_not_exposed(self):
        meta = bank_meta({"tag_types": {"topic": {"label": {"zh": "服务"}, "enrichment_field": "services"}}}, self.spec_dir)
        self.assertEqual(meta["tagTypes"], {"topic": {"label": {"zh": "服务"}}})

    def covers(self, topics: dict, families: tuple[str, ...] = ("A", "B")) -> dict:
        (self.spec_dir / "covers.json").write_text(
            json.dumps({"groups": [{"hue": 48, "topics": topics}]}), encoding="utf-8")
        return {**self.families({"families": [{"name": {"zh": "甲"}, "topics": list(families)}]}), "topic_covers": "covers.json"}

    def test_cover_has_motif_hue_and_seed(self):
        meta = bank_meta(self.covers({"A": "drum", "B": {"motif": "fan", "seed": 9}}), self.spec_dir)
        self.assertEqual(meta["topicCovers"], {
            "A": {"motif": "drum", "hue": 48, "seed": cover_seed("A")},
            "B": {"motif": "fan", "hue": 48, "seed": 9},
        })

    def test_another_name_for_the_same_thing_shares_the_cover(self):
        covers = bank_meta(self.covers({"A": "drum", "B": {"same_as": "A"}}), self.spec_dir)["topicCovers"]
        self.assertEqual(covers["B"], covers["A"])

    def test_topic_without_cover_is_rejected(self):
        with self.assertRaisesRegex(ValueError, "没有封面.*B"):
            bank_meta(self.covers({"A": "drum"}), self.spec_dir)

    def test_cover_of_unknown_topic_is_rejected(self):
        with self.assertRaisesRegex(ValueError, "没有的考点.*Bb"):
            bank_meta(self.covers({"A": "drum", "B": "fan", "Bb": "city"}), self.spec_dir)

    def test_same_as_must_point_to_a_drawn_cover(self):
        for target in ("C", "B"):
            with self.subTest(target=target), self.assertRaisesRegex(ValueError, "same_as"):
                bank_meta(self.covers({"A": "drum", "B": {"same_as": target}}), self.spec_dir)

    def test_seed_depends_only_on_the_name(self):
        self.assertEqual(cover_seed("A"), 7 * 31 + ord("A"))
        self.assertLess(cover_seed("長い名前" * 9), 2 ** 32)

    def summaries(self, texts: dict) -> dict:
        (self.spec_dir / "summaries.json").write_text(json.dumps({"topics": texts}), encoding="utf-8")
        return {**self.families({"families": [{"name": {"zh": "甲"}, "topics": ["A", "B"]}]}), "topic_summaries": "summaries.json"}

    def test_summary_of_the_same_thing_under_another_name(self):
        text = {"zh": "一句话", "ja": "ひとこと"}
        meta = bank_meta(self.summaries({"A": text, "B": {"same_as": "A"}}), self.spec_dir)
        self.assertEqual(meta["topicSummaries"], {"A": text, "B": text})
        self.assertIsNone(bank_meta({}, self.spec_dir)["topicSummaries"])

    def test_incomplete_summaries_are_rejected(self):
        text = {"zh": "一句话", "ja": "ひとこと"}
        for reason, texts in {
            "没有说明.*B": {"A": text},
            "没有的考点.*Bb": {"A": text, "B": text, "Bb": text},
            "缺.*ja.*B": {"A": text, "B": {"zh": "一句话", "ja": " "}},
            "same_as.*B": {"A": text, "B": {"same_as": "C"}},
        }.items():
            with self.subTest(reason=reason), self.assertRaisesRegex(ValueError, reason):
                bank_meta(self.summaries(texts), self.spec_dir)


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

    def test_every_topic_of_every_bank_has_a_cover(self):
        for path in sorted(ROOT.glob("banks/*/enrich_spec.json")):
            with self.subTest(bank=path.parent.name):
                meta = bank_meta(json.loads(path.read_text(encoding="utf-8")), path.parent)
                topics = [t for f in meta["topicFamilies"] or [] for t in f["topics"]]
                topics += [t for d in meta["topicTree"] or [] for g in d["groups"] for t in g["topics"]]
                self.assertTrue(topics)
                self.assertEqual([t for t in topics if t not in meta["topicCovers"]], [])

    def test_covers_follow_the_groups_and_do_not_look_alike(self):
        """一个大类一种颜色；同一类里没有两个考点用同一种画法（同一样东西的两个叫法除外）。"""
        for path in sorted(ROOT.glob("banks/*/enrich_spec.json")):
            meta = bank_meta(json.loads(path.read_text(encoding="utf-8")), path.parent)
            groups = [f["topics"] for f in meta["topicFamilies"] or []]
            groups += [[t for g in d["groups"] for t in g["topics"]] for d in meta["topicTree"] or []]
            for topics in groups:
                with self.subTest(bank=path.parent.name, first=topics[0]):
                    covers = [meta["topicCovers"][t] for t in topics]
                    self.assertEqual(len({c["hue"] for c in covers}), 1)
                    drawn = {(c["motif"], c["seed"]) for c in covers}
                    self.assertEqual(len({motif for motif, _ in drawn}), len(drawn))

    def test_every_topic_of_every_bank_has_a_summary_in_both_languages(self):
        for path in sorted(ROOT.glob("banks/*/enrich_spec.json")):
            with self.subTest(bank=path.parent.name):
                spec = json.loads(path.read_text(encoding="utf-8"))
                summaries = bank_meta(spec, path.parent)["topicSummaries"]
                self.assertEqual(summaries.keys(), spec_topics(spec, path.parent))
                for lang in SUMMARY_LOCALES:
                    self.assertEqual([t for t, text in summaries.items() if not text[lang].strip()], [], lang)


if __name__ == "__main__":
    unittest.main()
