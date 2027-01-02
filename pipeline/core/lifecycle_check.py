"""
停用清单核对：官方新停了什么、题库里有、还没标。只报告，⛔ 不改任何文件。

    python3 pipeline/core/lifecycle_check.py <bank>

官方把停用分三张清单（PAGES）：不再收新客 · 定了停的日子 · 已经停了。逐条去题目里找名字，
减掉已标停用的题与 currency.json 的 reviewed（看过、不用标的），剩下的就是要看的。
另外列出落后了的标记：官方写的停用日期变了，或清单里已经没有这个名字。

退出码：0 没有要看的 · 1 有 · 2 没核对成。
页面取不到、改了版、读不懂都算没核对成，⛔ 不当成「没有新停的」。

只按清单上的名字找。题面用了别的叫法、清单里没单列的子功能，这里找不到。
"""
import json
import re
import sys
import urllib.request
from dataclasses import dataclass
from datetime import date, datetime
from html.parser import HTMLParser
from pathlib import Path

from currency import Currency, load_currency
from facetext import FacePreparer
from load import fold_duplicates
from paths import REPO, data_root

NOTHING_NEW, FOUND, COULD_NOT_CHECK = 0, 1, 2


@dataclass(frozen=True)
class Page:
    slug: str
    title: str                   # 页面的大标题，用来确认到的是这一页
    headers: tuple[str, ...]
    say: str

    @property
    def url(self) -> str:
        return f"https://docs.aws.amazon.com/general/latest/gr/{self.slug}.html"


ANNOUNCED, ENDS = "Announcement Date", "End of Support Date"
PAGES = (
    Page("maintenance_services", "Services in Maintenance", ("Service", ANNOUNCED, "Resources"), "不再收新客"),
    Page("sunset_services", "Services in Sunset", ("Service", ANNOUNCED, ENDS, "Recommended alternative"), "定了停的日子"),
    Page("full_shutdown_services", "Services in Full Shutdown", ("Service", ENDS), "已经停了"),
)


class PageError(Exception):
    """官方页面取不到，或与认得的样子不一样。"""


@dataclass(frozen=True)
class Entry:
    """清单里的一行。"""
    page: Page
    name: str
    announced: date | None
    ends: date | None
    link: str | None


# ── 读页面 ──

class _TableReader(HTMLParser):
    """读出大标题与每一张表：一行是几格字，和格里第一个链接。"""

    def __init__(self):
        super().__init__()
        self.title, self.tables = "", []
        self._in_title, self._cell, self._link = False, None, None

    def handle_starttag(self, tag, attrs):
        if tag == "h1":
            self._in_title = True
        elif tag == "table":
            self.tables.append([])
        elif tag == "tr" and self.tables:
            self.tables[-1].append([])
            self._link = None
        elif tag in ("td", "th") and self.tables and self.tables[-1]:
            self._cell = []
        elif tag == "a" and self._cell is not None and self._link is None:
            self._link = dict(attrs).get("href")

    def handle_endtag(self, tag):
        if tag == "h1":
            self._in_title = False
        elif tag in ("td", "th") and self._cell is not None:
            self.tables[-1][-1].append((_squeeze("".join(self._cell)), self._link))
            self._cell = None

    def handle_data(self, data):
        if self._in_title:
            self.title += data
        elif self._cell is not None:
            self._cell.append(data)


def _squeeze(text: str) -> str:
    return re.sub(r"\s+", " ", text).strip()


def parse_page(page: Page, html: str) -> list[Entry]:
    """一页清单的每一行。与认得的样子有一处不同就报错：猜着读，漏掉的那几行不会有人知道。"""
    reader = _TableReader()
    reader.feed(html)
    if _squeeze(reader.title) != page.title:
        raise PageError(f"{page.url} 的标题是「{_squeeze(reader.title)}」，应为「{page.title}」")
    if len(reader.tables) != 1:
        raise PageError(f"{page.url} 里有 {len(reader.tables)} 张表，应为 1 张")
    header, *rows = [row for row in reader.tables[0] if row] or [[]]
    if tuple(text for text, _ in header) != page.headers:
        raise PageError(f"{page.url} 的表头是 {[text for text, _ in header]}，应为 {list(page.headers)}")
    if not rows:
        raise PageError(f"{page.url} 的表里一行都没有")
    return [_read_row(page, row) for row in rows]


def _read_row(page: Page, row: list) -> Entry:
    if len(row) != len(page.headers) or not row[0][0]:
        raise PageError(f"{page.url} 有一行读不懂：{[text for text, _ in row]}")
    cells = dict(zip(page.headers, (text for text, _ in row)))
    return Entry(page, cells["Service"], _read_date(page, cells.get(ANNOUNCED)), _read_date(page, cells.get(ENDS)), row[-1][1])


def _read_date(page: Page, text: str | None) -> date | None:
    """text 是 None：这张清单没有这一列。"""
    if text is None:
        return None
    try:
        return datetime.strptime(text, "%B %d, %Y").date()
    except ValueError:
        raise PageError(f"{page.url} 的日期读不懂：「{text}」") from None


def fetch_page(page: Page) -> str:
    request = urllib.request.Request(page.url, headers={"User-Agent": "Mozilla/5.0 (compatible; lifecycle-check)"})
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            if response.status != 200 or response.url != page.url:
                raise PageError(f"{page.url} 没给出这一页（{response.status}，{response.url}）")
            return response.read().decode("utf-8")
    except (OSError, UnicodeDecodeError) as e:
        raise PageError(f"{page.url} 取不到：{e}") from e


# ── 在题目里找 ──

VENDOR_RE = re.compile(r"^(?:AWS|Amazon)\s+")
ALIAS_RE = re.compile(r"(?:(?:AWS|Amazon)\s+)?[A-Z][A-Za-z0-9]*[A-Z][A-Za-z0-9]*")  # 括号里的另一个名字：SNS、Amazon QLDB
SHORT = 3                        # 去掉厂商名后这么短的，单独找会找到别的词


def _spellings(part: str) -> list[str]:
    """一个名字的几种写法：去掉括号、括号里的别名，都不带厂商名（太短的除外）。"""
    names = [_squeeze(re.sub(r"\([^)]*\)", " ", part))] + [a for a in re.findall(r"\(([^)]*)\)", part) if ALIAS_RE.fullmatch(a)]
    bare = [(VENDOR_RE.sub("", n), n) for n in names]
    return [short if len(short) > SHORT else full for short, full in bare]


def _pattern(spellings: list[str]) -> re.Pattern:
    """题目是中日文夹着英文，没有空格隔开，所以只看两边是不是还连着字母数字。"""
    words = ("|".join(r"\s+".join(map(re.escape, s.split())) for s in spellings))
    return re.compile(rf"(?<![A-Za-z0-9])(?:{words})(?![A-Za-z0-9])")


def questions_mentioning(official_name: str, questions: list[dict]) -> list[int]:
    """题干或选项里出现了这个名字的题。「服务 – 功能」：功能名有两个词以上就单独找，只有一个词的要和服务名一起出现。"""
    service, _, feature = official_name.partition(" – ")
    wanted = [_pattern(_spellings(feature or service))]
    if feature and len(re.sub(r"\([^)]*\)", "", feature).split()) < 2:
        wanted.append(_pattern(_spellings(service)))
    found = []
    for q in questions:
        text = "\n".join([q["stem"], *(c["body"] for c in q["choices"])])
        if all(p.search(text) for p in wanted):
            found.append(q["no"])
    return found


# ── 与现有标记比 ──

@dataclass(frozen=True)
class Unmarked:
    entry: Entry
    questions: list[int]


@dataclass(frozen=True)
class Stale:
    key: str
    why: str


@dataclass(frozen=True)
class Report:
    unmarked: list[Unmarked]
    stale: list[Stale]


def compare(entries: list[Entry], questions: list[dict], marks: Currency | None, retired_numbers: set[int]) -> Report:
    reviewed: dict[str, set[int]] = {}
    for r in marks.reviewed if marks else ():
        reviewed.setdefault(r.official_name, set()).update(r.questions)
    unmarked = []
    for e in entries:
        left = [no for no in questions_mentioning(e.name, questions) if no not in retired_numbers | reviewed.get(e.name, set())]
        if left:
            unmarked.append(Unmarked(e, left))
    return Report(unmarked, _stale_marks(entries, marks) if marks else [])


def _stale_marks(entries: list[Entry], marks: Currency) -> list[Stale]:
    listed: dict[str, list[Entry]] = {}
    for e in entries:
        listed.setdefault(e.name, []).append(e)
    stale = []
    for item in marks.items:
        names = marks.official_names.get(item.key, ())
        gone = [n for n in names if n not in listed]
        if gone:
            stale.append(Stale(item.key, f"官方清单里没有这个名字了：{'、'.join(gone)}"))
            continue
        ends = max((e.ends for n in names for e in listed[n] if e.ends), default=None)
        if ends and (item.ended_on is None or ends > date.fromisoformat(item.ended_on)):
            stale.append(Stale(item.key, f"官方写的停用日期是 {ends}，标记里是 {item.ended_on or '没有'}"))
    return stale


# ── 命令 ──

def load_questions(bank: str, data_dir: Path) -> list[dict]:
    """进库的那些题，题面整理过：素材里的服务名常是机翻或断开的，⛔ 不直接在素材里找。"""
    spec_path = REPO / "pipeline" / "banks" / bank / "enrich_spec.json"
    spec = json.loads(spec_path.read_text(encoding="utf-8")) if spec_path.exists() else {}
    questions = json.loads((data_dir / "enriched.json").read_text(encoding="utf-8"))["questions"]
    FacePreparer(spec, spec_path.parent, data_dir).prepare(questions)
    kept, _ = fold_duplicates([q for q in questions if q["choices"]])
    return kept


def run(bank: str, data_dir: Path, fetch=fetch_page) -> int:
    questions = load_questions(bank, data_dir)
    if not questions:
        print("✗ 题库里一道题都没有，没核对成")
        return COULD_NOT_CHECK
    marks = load_currency(data_dir, {q["no"] for q in questions})
    try:
        pages = [parse_page(p, fetch(p)) for p in PAGES]
    except PageError as e:
        print(f"✗ 没核对成：{e}")
        return COULD_NOT_CHECK
    print(f"官方清单 {' + '.join(str(len(p)) for p in pages)} 条（{'、'.join(p.say for p in PAGES)}），题库 {len(questions)} 题")
    report = compare([e for p in pages for e in p], questions, marks, marks.retired_numbers if marks else set())
    if report.unmarked:
        print("\n题库里有、还没标也没看过的：")
        for u in report.unmarked:
            when = f"{u.entry.ends} 停" if u.entry.ends else f"{u.entry.announced} 公布"
            print(f"  {u.entry.name}（{u.entry.page.say}，{when}） {' '.join(f'#{n}' for n in u.questions)}")
            print(f"    {u.entry.link or u.entry.page.url}")
    if report.stale:
        print("\n标记要跟着改的：")
        for s in report.stale:
            print(f"  {s.key}：{s.why}")
    if not report.unmarked and not report.stale:
        print("✓ 没有新停的，标记也都对得上")
        return NOTHING_NEW
    return FOUND


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(f"用法：{sys.argv[0]} <bank>")
    sys.exit(run(sys.argv[1], data_root() / sys.argv[1]))
