"""
课（$MELETE_DATA_ROOT/<bank>/lessons.json）：把一个题库按考纲的任务切成一课一课，每道题归到一课，再挑出精选。

课和考点标签（tag.type = topic，AWS 题库里是服务名）是两回事：一课讲一件要学会的事，常常跨几个服务。
没有这个文件的题库没有课，一切照旧。

  tasks     考纲的任务：code 是编号，domain 是它所在的考纲域，official 是考纲原文
  lessons   课，次序就是显示的次序；同一个任务的课要挨在一起。没有题的课也可以列
  questions 一题一行：lesson 是它归哪一课，related 是另外沾边的课（最多 2 个）
            basis 是归到那里的依据，unsure 是拿不准的 —— 给维护的人看，不进库
  featured  精选的题；why 是为什么选它，不进库

有一处不对就整份拒绝：漏掉一题，按课练时就永远看不到它，而且界面上看不出来。
"""
import json
import re
from collections import Counter
from dataclasses import dataclass
from pathlib import Path

LESSONS_FILE = "lessons.json"
LANGUAGES = ("zh", "ja")
MAX_RELATED = 2

TASK_KEYS = {"code", "domain", "name", "official"}
LESSON_KEYS = {"key", "task", "title", "scope", "services"}
QUESTION_KEYS = {"no", "lesson", "related", "basis"}
FEATURED_KEYS = {"no", "why"}
KEY_RE = re.compile(r"^[a-z0-9]+(-[a-z0-9]+)*$")


class LessonsError(Exception):
    """课的清单格式不对，或者题目归得不全、不对。"""

    def __init__(self, problems: list[str]):
        super().__init__(f"{len(problems)} 个问题")
        self.problems = problems


@dataclass(frozen=True)
class Task:
    code: str
    domain: int
    name: dict


@dataclass(frozen=True)
class Lesson:
    key: str
    task: str
    title: dict
    scope: dict
    services: list


@dataclass(frozen=True)
class Lessons:
    tasks: tuple[Task, ...]
    lessons: tuple[Lesson, ...]
    main: dict[int, str]                  # 题号 → 归哪一课
    related: dict[int, tuple[str, ...]]   # 题号 → 沾边的课
    featured: frozenset[int]


def _is_text(value) -> bool:
    return isinstance(value, dict) and set(value) == set(LANGUAGES) and all(isinstance(v, str) and v.strip() for v in value.values())


def _marks(numbers) -> str:
    return " ".join(f"#{n}" for n in sorted(numbers))


def _repeated(values) -> list:
    return [v for v, n in Counter(values).items() if n > 1]


def parse_lessons(doc: dict, numbers: set[int], retired: set[int]) -> Lessons:
    """校验并展开。numbers 是进库的题号，retired 是其中停用的；问题一次报全。"""
    problems: list[str] = []

    def need(ok, message: str) -> bool:
        if not ok:
            problems.append(message)
        return bool(ok)

    def entries(section: str, keys: set, optional: frozenset = frozenset()) -> list[dict]:
        rows = doc.get(section)
        if not need(isinstance(rows, list), f"{section} 应为数组"):
            return []
        good = [r for r in rows if isinstance(r, dict) and keys <= set(r) <= keys | optional]
        need(len(good) == len(rows), f"{section}: 有 {len(rows) - len(good)} 条的字段不是 {sorted(keys)}")
        return good

    tasks = entries("tasks", TASK_KEYS)
    for t in tasks:
        need(isinstance(t["domain"], int) and _is_text(t["name"]), f"任务 {t['code']}：domain 是数字，name 要有 {LANGUAGES} 两种语言")
    codes = [t["code"] for t in tasks]
    need(not _repeated(codes), f"任务编号重复：{_repeated(codes)}")

    lessons = entries("lessons", LESSON_KEYS)
    for x in lessons:
        need(isinstance(x["key"], str) and KEY_RE.match(x["key"]), f"{x['key']}：key 只用小写字母、数字和连字符")
        need(x["task"] in codes, f"{x['key']}：没有这个任务：{x['task']}")
        need(_is_text(x["title"]) and _is_text(x["scope"]), f"{x['key']}：title 与 scope 要有 {LANGUAGES} 两种语言")
        need(isinstance(x["services"], list) and all(isinstance(s, str) and s.strip() for s in x["services"]), f"{x['key']}：services 是服务名的数组")
    keys = [x["key"] for x in lessons]
    for key in _repeated(keys):
        need(False, f"key 重复：{key}")
    for language in LANGUAGES:
        names = [x["title"][language] for x in lessons if _is_text(x["title"])]
        need(not _repeated(names), f"名字重复：{_repeated(names)}")
    placed = [codes.index(x["task"]) for x in lessons if x["task"] in codes]
    need(placed == sorted(placed), "课的次序要跟着 tasks 的次序，同一个任务的挨在一起")

    questions = entries("questions", QUESTION_KEYS, frozenset({"unsure"}))
    for q in questions:
        where, related = f"#{q['no']}", q["related"]
        for key in [q["lesson"], *related]:
            need(key in keys, f"{where}：没有这一课：{key}")
        need(len(related) <= MAX_RELATED, f"{where}：相关的课最多 {MAX_RELATED} 个")
        need(q["lesson"] not in related, f"{where}：相关的课不能是自己")
        need(not _repeated(related), f"{where}：相关的课重复")
    listed = [q["no"] for q in questions]
    for label, bad in {
        "归了不止一课的题": _repeated(listed),
        "题库里没有这些题": set(listed) - numbers,
        "停用的题不归课": set(listed) & retired,
        "没有归到课的题": numbers - retired - set(listed),
    }.items():
        need(not bad, f"{label}：{_marks(bad)}")

    featured = entries("featured", FEATURED_KEYS)
    chosen = [f["no"] for f in featured]
    for f in featured:
        need(isinstance(f["why"], str) and f["why"].strip(), f"精选 #{f['no']}：要写为什么选它")
    for label, bad in {
        "精选重复": _repeated(chosen),
        "停用的题不能精选": set(chosen) & retired,
        "没有归到课，不能精选": set(chosen) - set(listed) - retired,
    }.items():
        need(not bad, f"{label}：{_marks(bad)}")

    if problems:
        raise LessonsError(problems)
    return Lessons(
        tasks=tuple(Task(t["code"], t["domain"], t["name"]) for t in tasks),
        lessons=tuple(Lesson(**{k: x[k] for k in LESSON_KEYS}) for x in lessons),
        main={q["no"]: q["lesson"] for q in questions},
        related={q["no"]: tuple(q["related"]) for q in questions},
        featured=frozenset(chosen))


def load_lessons(data_dir: Path, numbers: set[int], retired: set[int]) -> Lessons | None:
    """没有这个文件 = 这个题库没有课。"""
    path = data_dir / LESSONS_FILE
    if not path.exists():
        return None
    return parse_lessons(json.loads(path.read_text(encoding="utf-8")), numbers, retired)
