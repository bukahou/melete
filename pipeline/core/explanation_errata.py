#!/usr/bin/env python3
"""
解析与点评的勘误（$MELETE_DATA_ROOT/<bank>/explanation_errata.json）：说法过时或写错了的地方，逐处改。

与题面勘误（facetext.py）同一套规矩：只改进库的文字，enriched.json、choice_notes.json 与各语言的译文一字不动，
随时能对照原文；find 在那段文字里必须恰好出现一次，有一条对不上就整批拒绝。

每条都要写齐每一种语言：只改一种，换个语言看就又是错的。依据写在 basis，source 是读到它的官方网页；
错在与题目自己写的话对不上、或者算错数的，source 写「题面」「算式」。

    python3 pipeline/core/explanation_errata.py <bank>   # 逐条列出；有对不上的退出码 1（只读，不连库）
"""
import json
import re
import sys
from pathlib import Path

ERRATA_FILE = "explanation_errata.json"
LANGUAGES = ("zh", "ja")
FIELD_RE = re.compile(r"^(explanation|dispute|note:[A-Z])$")
INTERNAL_SOURCES = ("题面", "算式")
KEYS = {"no", "field", "basis", "source", *LANGUAGES}

# 语言 → (题号, 字段) → 文字
Texts = dict[str, dict[tuple[int, str], str]]


class ExplanationErrataError(Exception):
    """勘误的格式不对，或定位不到唯一一处。"""

    def __init__(self, problems: list[str]):
        super().__init__(f"{len(problems)} 个问题")
        self.problems = problems


def parse_explanation_errata(doc: dict) -> list[dict]:
    items = doc.get("items")
    if not isinstance(items, list):
        raise ExplanationErrataError(["缺少 items 数组"])
    problems = []
    for i, it in enumerate(items):
        where = f"第 {i + 1} 条"
        if not isinstance(it, dict) or set(it) != KEYS:
            problems.append(f"{where}: 字段应为 {sorted(KEYS)}")
            continue
        where = f"{where}（#{it['no']} {it['field']}）"
        if not isinstance(it["no"], int) or not isinstance(it["field"], str) or not FIELD_RE.match(it["field"]):
            problems.append(f"{where}: no 应为整数，field 应为 explanation、dispute 或 note:<选项>")
        for lang in LANGUAGES:
            edit = it[lang]
            if not isinstance(edit, dict) or set(edit) != {"find", "replace"} or not all(isinstance(v, str) for v in edit.values()):
                problems.append(f"{where}: {lang} 应为 find 与 replace")
            elif not edit["find"] or edit["find"] == edit["replace"]:
                problems.append(f"{where}: {lang} 的 find 为空或与 replace 相同")
        if not str(it["basis"]).strip():
            problems.append(f"{where}: 没写依据")
        if not str(it["source"]).startswith("https://") and it["source"] not in INTERNAL_SOURCES:
            problems.append(f"{where}: source 应为官方网页，或 {INTERNAL_SOURCES} 之一")
    if problems:
        raise ExplanationErrataError(problems)
    return items


def load_explanation_errata(data_dir: Path) -> list[dict]:
    path = data_dir / ERRATA_FILE
    if not path.exists():
        return []
    return parse_explanation_errata(json.loads(path.read_text(encoding="utf-8")))


def apply_explanation_errata(items: list[dict], texts: Texts) -> int:
    """就地改 texts，返回改了几条。同一段文字的几条按原文位置一起换，不受先后影响；有一条不成立就一处都不改。"""
    problems: list[str] = []
    spans: dict[tuple[str, int, str], list[tuple[int, int, str]]] = {}
    for it in items:
        for lang in LANGUAGES:
            where = f"#{it['no']} {it['field']} {lang}"
            text = texts.get(lang, {}).get((it["no"], it["field"]))
            if text is None:
                problems.append(f"{where}: 没有这段文字")
                continue
            find = it[lang]["find"]
            hits = [m.start() for m in re.finditer(f"(?={re.escape(find)})", text)]
            if len(hits) != 1:
                problems.append(f"{where}: {find!r} 出现 {len(hits)} 次（应恰好 1 次）")
                continue
            spans.setdefault((lang, it["no"], it["field"]), []).append((hits[0], hits[0] + len(find), it[lang]["replace"]))
    for (lang, no, field), found in spans.items():
        found.sort()
        if any(a[1] > b[0] for a, b in zip(found, found[1:])):
            problems.append(f"#{no} {field} {lang}: 有两条勘误改的是同一处")
    if problems:
        raise ExplanationErrataError(problems)
    for (lang, no, field), found in spans.items():
        text = texts[lang][(no, field)]
        for start, end, replace in reversed(found):
            text = text[:start] + replace + text[end:]
        texts[lang][(no, field)] = text
    return len(items)


# ---------- 管道里的三份数据 ⇄ Texts ----------

def gather_texts(explanations: dict[str, dict[int, dict]], notes: dict[str, dict[int, dict]]) -> Texts:
    """explanations：语言 → 题号 → 带 explanation 的那一份；notes：语言 → 题号 → 点评（choices、dispute）。"""
    texts: Texts = {lang: {} for lang in {*explanations, *notes}}
    for lang, by_no in explanations.items():
        texts[lang].update({(no, "explanation"): e["explanation"] for no, e in by_no.items() if e.get("explanation")})
    for lang, by_no in notes.items():
        for no, item in by_no.items():
            texts[lang].update({(no, f"note:{label}"): body for label, body in item["choices"].items()})
            if item.get("dispute"):
                texts[lang][(no, "dispute")] = item["dispute"]
    return texts


def put_back_texts(texts: Texts, items: list[dict], explanations: dict[str, dict[int, dict]], notes: dict[str, dict[int, dict]]) -> None:
    """把勘误过的几段写回原来的位置（只动 items 提到的）。"""
    for it in items:
        no, field = it["no"], it["field"]
        for lang in LANGUAGES:
            text = texts[lang][(no, field)]
            if field == "explanation":
                explanations[lang][no]["explanation"] = text
            elif field == "dispute":
                notes[lang][no]["dispute"] = text
            else:
                notes[lang][no]["choices"][field.split(":", 1)[1]] = text


def correct_explanations(data_dir: Path, explanations: dict[str, dict[int, dict]], notes: dict[str, dict[int, dict]]) -> int:
    """导入时用的一步：读勘误、套用、写回。没有勘误文件就什么都不做。"""
    items = load_explanation_errata(data_dir)
    if not items:
        return 0
    texts = gather_texts(explanations, notes)
    n = apply_explanation_errata(items, texts)
    put_back_texts(texts, items, explanations, notes)
    return n


def main() -> None:
    import argparse

    from paths import bank_dir

    ap = argparse.ArgumentParser(description="核对解析勘误能不能套上（只读，不写任何文件）")
    ap.add_argument("bank")
    folder = bank_dir(ap.parse_args().bank)

    def read(name: str) -> dict:
        return json.loads((folder / name).read_text(encoding="utf-8"))

    explanations = {"zh": {q["no"]: q["enrichment"] for q in read("enriched.json")["questions"] if q.get("enrichment")},
                    "ja": {it["no"]: it for it in read("translated.ja.json")["items"]}}
    notes = {lang: {it["no"]: it for it in read(name)["items"]}
             for lang, name in (("zh", "choice_notes.json"), ("ja", "choice_notes.ja.json"))}
    try:
        items = load_explanation_errata(folder)
        correct_explanations(folder, explanations, notes)
    except ExplanationErrataError as e:
        print(f"✗ 解析勘误不成立（{len(e.problems)} 个问题）：")
        for p in e.problems[:40]:
            print(f"    {p}")
        sys.exit(1)
    for it in items:
        print(f"#{it['no']} {it['field']}  {it['zh']['find']!r} → {it['zh']['replace']!r}")
    print(f"✓ {len(items)} 条，{len({it['no'] for it in items})} 题")


if __name__ == "__main__":
    main()
