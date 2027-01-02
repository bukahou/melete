"""
题目的时效标记（$MELETE_DATA_ROOT/<bank>/currency.json）：哪些题要靠已经停用的东西才答得出，哪些题面用了旧名字。

没有这个文件的题库一切照旧。文件里没提到的题就是正常的题，⛔ 不用一题一行写「正常」。

  retired  停用的东西，一样一条。questions 是【不靠它就答不出】的题；只在错误选项里出现的不算
           stage：closed 不收新客、老客还能用 · ending 定了停的日子 · ended 已经停了
           endedOn 缺省 = 官方没写哪天停的（只有 ended 可以没有）；replacement 缺省 = 官方没给替代
           uses 是这题怎么靠它的，给维护的人看，不进库
  renamed  题面用的旧说法。kind：renamed 只是改了名字 · superseded 旧做法还能用、官方推荐新的
  reviewed 官方停用清单里有、题库里也出现、看过之后不用标的题（lifecycle_check.py 用，不进库）

格式或题号有一处不对就整份拒绝：标错一题，用户就少做一题或多做一题，而且界面上看不出来。
"""
import json
import re
from dataclasses import dataclass
from datetime import date
from pathlib import Path

CURRENCY_FILE = "currency.json"
LANGUAGES = ("zh", "ja")
STAGES = ("closed", "ending", "ended")
RENAME_KINDS = ("renamed", "superseded")
EXAM_STATUSES = ("listed", "parent", "not_listed")  # 考纲里点名 · 只点了上一级 · 没有

RETIRED_KEYS = {"key", "stage", "closedOn", "endedOn", "name", "what", "replacement", "exam", "officialNames", "questions", "sources"}
RENAMED_KEYS = {"key", "kind", "since", "oldName", "newName", "note", "questions", "sources"}
REVIEWED_KEYS = {"officialName", "questions", "why"}
KEY_RE = re.compile(r"^[a-z0-9]+(-[a-z0-9]+)*$")


class CurrencyError(Exception):
    """时效标记的格式不对，或标到了题库里没有的题。"""

    def __init__(self, problems: list[str]):
        super().__init__(f"{len(problems)} 个问题")
        self.problems = problems


@dataclass(frozen=True)
class CurrencyItem:
    """一条标记，字段与 currency_item 表一一对应。改名的条目：name 是旧名，replacement 是新名。"""
    key: str
    kind: str                    # retired | renamed | superseded
    stage: str | None
    closed_on: str | None
    ended_on: str | None
    since: str | None
    name: dict
    about: dict | None           # 停用的：它是什么；改名的：补充说明
    replacement: dict | None
    exam_status: str | None
    exam_name: str | None
    sources: list
    questions: tuple[int, ...]


@dataclass(frozen=True)
class ReviewedName:
    """官方停用清单里的一个名字，和题库里出现了它、看过之后不用标的题。"""
    official_name: str
    questions: tuple[int, ...]


@dataclass(frozen=True)
class Currency:
    checked_on: str
    items: tuple[CurrencyItem, ...]
    # 下面两项只有停用清单核对（lifecycle_check.py）用，不进库
    official_names: dict[str, tuple[str, ...]]  # 停用条目的 key → 它在官方清单里的名字，清单里没有的是空的
    reviewed: tuple[ReviewedName, ...]

    @property
    def retired_numbers(self) -> set[int]:
        return {no for i in self.items if i.kind == "retired" for no in i.questions}


def _is_date(value) -> bool:
    if not isinstance(value, str) or not re.fullmatch(r"\d{4}-\d{2}-\d{2}", value):
        return False
    try:
        date.fromisoformat(value)
    except ValueError:
        return False
    return True


def _is_text(value) -> bool:
    """每种展示语言都写了的文字。"""
    return isinstance(value, dict) and set(value) == set(LANGUAGES) and all(
        isinstance(v, str) and v.strip() for v in value.values())


class _Checker:
    def __init__(self, numbers: set[int]):
        self.numbers, self.problems, self.seen = numbers, [], set()

    def need(self, ok: bool, where: str, message: str) -> bool:
        if not ok:
            self.problems.append(f"{where}: {message}")
        return ok

    def common(self, where: str, it: dict, numbers: list) -> None:
        key = it["key"]
        self.need(isinstance(key, str) and bool(KEY_RE.match(key)), where, "key 只用小写字母、数字和连字符")
        self.need(key not in self.seen, where, f"key 重复：{key}")
        self.seen.add(key)
        sources = it["sources"]
        self.need(isinstance(sources, list) and bool(sources) and all(
            isinstance(s, dict) and set(s) == {"url", "quote"} and str(s["url"]).startswith("https://") and str(s["quote"]).strip()
            for s in sources), where, "sources 至少一条，每条是 https 链接加读到的原文")
        self.numbers_exist(where, numbers)

    def numbers_exist(self, where: str, numbers) -> None:
        if self.need(isinstance(numbers, list) and bool(numbers) and all(isinstance(n, int) for n in numbers), where, "questions 不能为空，题号应为整数"):
            self.need(len(set(numbers)) == len(numbers), where, "题号重复")
            missing = sorted(set(numbers) - self.numbers)
            self.need(not missing, where, f"题库里没有这些题：{' '.join(f'#{n}' for n in missing)}")


def _retired(c: _Checker, where: str, it) -> CurrencyItem | None:
    if not c.need(isinstance(it, dict) and set(it) == RETIRED_KEYS, where, f"字段应为 {sorted(RETIRED_KEYS)}"):
        return None
    where = f"{where}（{it['key']}）"
    uses = it["questions"] if isinstance(it["questions"], list) else []
    shaped = all(isinstance(q, dict) and set(q) == {"no", "uses"} and str(q["uses"]).strip() for q in uses)
    c.need(shaped, where, "questions 每条是 no 与 uses")
    numbers = [q["no"] for q in uses] if shaped else []
    if shaped:
        c.common(where, it, numbers)
    for field in ("closedOn", "endedOn"):
        c.need(it[field] is None or _is_date(it[field]), where, f"{field} 应为 YYYY-MM-DD")
    if c.need(it["stage"] in STAGES, where, f"stage 应为 {STAGES} 之一"):
        c.need(it["stage"] != "closed" or it["closedOn"] is not None, where, "不收新客的要写 closedOn")
        c.need(it["stage"] != "ending" or it["endedOn"] is not None, where, "定了停的日子的要写 endedOn")
    for field in ("name", "what"):
        c.need(_is_text(it[field]), where, f"{field} 要有 {LANGUAGES} 两种语言")
    c.need(it["replacement"] is None or _is_text(it["replacement"]), where, f"replacement 要有 {LANGUAGES} 两种语言，或者为 null")
    official = it["officialNames"]
    c.need(isinstance(official, list) and all(isinstance(n, str) and n.strip() for n in official), where, "officialNames 是官方清单里的名字，没有就是空数组")
    exam = it["exam"]
    exam_ok = c.need(isinstance(exam, dict) and set(exam) == {"status", "name"} and exam["status"] in EXAM_STATUSES,
                     where, f"exam 是 status（{EXAM_STATUSES}）与 name")
    return CurrencyItem(
        key=it["key"], kind="retired", stage=it["stage"], closed_on=it["closedOn"], ended_on=it["endedOn"], since=None,
        name=it["name"], about=it["what"], replacement=it["replacement"],
        exam_status=exam["status"] if exam_ok else None, exam_name=(exam["name"] or None) if exam_ok else None,
        sources=it["sources"], questions=tuple(numbers))


def _renamed(c: _Checker, where: str, it) -> CurrencyItem | None:
    if not c.need(isinstance(it, dict) and set(it) == RENAMED_KEYS, where, f"字段应为 {sorted(RENAMED_KEYS)}"):
        return None
    where = f"{where}（{it['key']}）"
    c.common(where, it, it["questions"])
    c.need(it["kind"] in RENAME_KINDS, where, f"kind 应为 {RENAME_KINDS} 之一")
    c.need(it["since"] is None or _is_date(f"{it['since']}-01"), where, "since 应为 YYYY-MM")
    for field in ("oldName", "newName"):
        c.need(_is_text(it[field]), where, f"{field} 要有 {LANGUAGES} 两种语言")
    c.need(it["oldName"] != it["newName"], where, "新旧名字一样")
    c.need(it["note"] is None or _is_text(it["note"]), where, f"note 要有 {LANGUAGES} 两种语言，或者为 null")
    return CurrencyItem(
        key=it["key"], kind=it["kind"], stage=None, closed_on=None, ended_on=None, since=it["since"],
        name=it["oldName"], about=it["note"], replacement=it["newName"], exam_status=None, exam_name=None,
        sources=it["sources"], questions=tuple(it["questions"]) if isinstance(it["questions"], list) else ())


def _reviewed(c: _Checker, where: str, it) -> ReviewedName | None:
    if not c.need(isinstance(it, dict) and set(it) == REVIEWED_KEYS, where, f"字段应为 {sorted(REVIEWED_KEYS)}"):
        return None
    c.need(isinstance(it["why"], str) and bool(it["why"].strip()), where, "why 要写为什么不用标")
    c.numbers_exist(where, it["questions"])
    return ReviewedName(it["officialName"], tuple(it["questions"]) if isinstance(it["questions"], list) else ())


def parse_currency(doc: dict, numbers: set[int]) -> Currency:
    """校验并展开。numbers 是进库的题号；任何一处不合格都整份拒绝。"""
    c = _Checker(numbers)

    def each(section, read) -> list:
        entries = doc.get(section)
        if not c.need(isinstance(entries, list), section, "应为数组"):
            return []
        return [read(c, f"{section} 第 {i + 1} 条", it) for i, it in enumerate(entries)]

    items, reviewed = each("retired", _retired) + each("renamed", _renamed), each("reviewed", _reviewed)
    c.need(_is_date(doc.get("checkedOn")), "checkedOn", "应为 YYYY-MM-DD（核对官方清单的日子）")
    if c.problems:
        raise CurrencyError(c.problems)
    return Currency(checked_on=doc["checkedOn"], items=tuple(items), reviewed=tuple(reviewed),
                    official_names={it["key"]: tuple(it["officialNames"]) for it in doc["retired"]})


def load_currency(data_dir: Path, numbers: set[int]) -> Currency | None:
    """没有这个文件 = 这个题库没有时效标记。"""
    path = data_dir / CURRENCY_FILE
    if not path.exists():
        return None
    return parse_currency(json.loads(path.read_text(encoding="utf-8")), numbers)
