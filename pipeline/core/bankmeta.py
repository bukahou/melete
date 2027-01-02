"""
bank.meta 的组装：题库的自描述展示元数据 —— 标签轴叫什么、考纲权重、及格线、考点怎么分组与称呼。

前端不得写死这些词，换一个题库只有这里不同。键名用 camelCase，与 OpenAPI 的 BankMeta 对齐，后端不做二次映射。
只用标准库、不碰数据库，所以能在 CI 里测；写进库是 load.py 的事。
"""
import json
from pathlib import Path


def bank_meta(spec: dict, spec_dir: Path) -> dict:
    """由题库的 enrich_spec 组装 bank.meta。spec 里没有的项写成 None。"""
    families, short_names = topic_families(spec, spec_dir)
    # enrichment_field 是导入侧的私事，不进 meta
    tag_types = {t: {k: v for k, v in m.items() if k != "enrichment_field"}
                 for t, m in spec.get("tag_types", {}).items()}
    return {
        "shortName": spec.get("short_name"),           # 侧栏这种窄地方显示的名字；没有就显示全名
        "tagTypes": tag_types,
        "passScore": spec.get("pass_score"),
        "maxScore": spec.get("max_score"),
        "domains": spec.get("domains", {}),
        # 合格判断的分档规则（含安全线的公式）只在后端 passgrade 包里有一份；
        # 这里只透传题库显式指定的安全线，没写就不写，由后端按公式算。
        "safetyRate": spec.get("safety_rate"),
        "examQuestions": spec.get("exam_questions"),   # 给合格等级前至少要做满一场考试的题数
        "groupSize": spec.get("group_size"),           # 顺序练习按多少题一组
        "topicTree": topic_tree(spec),
        "topicFamilies": families,
        "topicShortNames": short_names,
        "topicCovers": topic_covers(spec, spec_dir),
        "topicSummaries": topic_summaries(spec, spec_dir),
        # 用语集按字母找时，名字开头的这些词不算（如厂商名）
        "termIndexSkip": spec.get("term_index_skip"),
        # 卷子（question.session）的显示名：session 是给机器的键，人要看「令和8年度」
        "sessionLabels": spec.get("session_labels"),
    }


def spec_topics(spec: dict, spec_dir: Path) -> set[str]:
    """这个题库声明过的全部考点：大类表里的，和封闭词表里的。"""
    families, _ = topic_families(spec, spec_dir)
    return {t for f in families or [] for t in f["topics"]} | {v["name"] for v in spec.get("topic_vocabulary") or []}


def topic_aliases(spec: dict, spec_dir: Path) -> dict[str, str]:
    """
    考点的别的叫法 → 规范名，来源是 spec 的 topic_aliases（相对 spec 目录的文件路径）；没有 ⇒ 空。

    规范名必须是题库声明过的考点，别名必须不是：两边都算考点的话，同一样东西又会变成两个。
    """
    ref = spec.get("topic_aliases")
    if not ref:
        return {}
    aliases = json.loads((spec_dir / ref).read_text(encoding="utf-8"))["aliases"]
    topics = spec_topics(spec, spec_dir)
    unknown = sorted({name for name in aliases.values() if name not in topics})
    if unknown:
        raise ValueError(f"topic_aliases 指到了没有声明过的考点：{', '.join(unknown)}")
    both = sorted(aliases.keys() & topics)
    if both:
        raise ValueError(f"这些名字既是别名又是考点，只能留一边：{', '.join(both)}")
    return aliases


def topic_field_of(spec: dict) -> str:
    """富化产物里哪一栏是考点，由题库 spec 自己声明。"""
    return spec.get("tag_types", {}).get("topic", {}).get("enrichment_field", "topics")


def use_canonical_topics(qs: list, aliases: dict[str, str], topic_field: str) -> dict[str, int]:
    """题上考点的别的叫法换成规范名，次序不变，两个叫法都有的只留一个。只改进库的，产物文件不动。返回 别名 → 换了几题。"""
    replaced: dict[str, int] = {}
    for q in qs:
        e = q.get("enrichment")
        if not e or not e.get(topic_field):
            continue
        for name in aliases.keys() & set(e[topic_field]):
            replaced[name] = replaced.get(name, 0) + 1
        e[topic_field] = list(dict.fromkeys(aliases.get(s, s) for s in e[topic_field]))
    return replaced


def cover_seed(name: str) -> int:
    """考点名 → 封面里随机部分的种子（32 位无符号）。同一个名字永远同一张画。"""
    seed = 7
    for ch in name:
        seed = (seed * 31 + ord(ch)) % 2 ** 32
    return seed


def topic_covers(spec: dict, spec_dir: Path) -> dict | None:
    """
    考点 → 封面 {motif, hue, seed}。motif 是画法的名字（按几何样子起，网页实现），
    这里只管「哪个考点用哪种画法、什么颜色」。

    来源是 spec 的 topic_covers：一个相对 spec 目录的文件路径。没有 ⇒ None，界面用通用画法。
    少了考点、写了不认识的考点都报错：界面上只会看到一张通用的画，看不出是漏了。
    """
    ref = spec.get("topic_covers")
    if not ref:
        return None
    covers: dict[str, dict] = {}
    for group in json.loads((spec_dir / ref).read_text(encoding="utf-8"))["groups"]:
        for topic, drawn in group["topics"].items():
            one = {"motif": drawn} if isinstance(drawn, str) else drawn
            covers[topic] = {"motif": one["motif"], "hue": group["hue"], "seed": one.get("seed", cover_seed(topic))}
    return per_topic(covers, spec_topics(spec, spec_dir), "topic_covers", "封面")


# 每个考点的说明都要写齐的语言：界面有这两种
SUMMARY_LOCALES = ("zh", "ja")


def topic_summaries(spec: dict, spec_dir: Path) -> dict | None:
    """
    考点 → 一句话说明 {语言: 句子}，写它是干什么的；首页大图与考点页显示。

    来源是 spec 的 topic_summaries：一个相对 spec 目录的文件路径。没有 ⇒ None，界面不显示说明。
    少了考点、少了语言都报错：界面上那一行会空着，看不出是漏了。
    """
    ref = spec.get("topic_summaries")
    if not ref:
        return None
    written = json.loads((spec_dir / ref).read_text(encoding="utf-8"))["topics"]
    summaries = per_topic(written, spec_topics(spec, spec_dir), "topic_summaries", "说明")
    for lang in SUMMARY_LOCALES:
        blank = sorted(t for t, text in summaries.items() if not text.get(lang, "").strip())
        if blank:
            raise ValueError(f"这些考点的说明缺 {lang}：{', '.join(blank)}")
    return summaries


def per_topic(written: dict[str, dict], topics: set[str], key: str, what: str) -> dict[str, dict]:
    """
    「一个考点一份」的配置：核对不多不少正好是题库的全部考点。

    :param key:  spec 里的键名，报错时指路
    :param what: 每个考点写的是什么，报错时用
    """
    missing, unknown = sorted(topics - written.keys()), sorted(written.keys() - topics)
    if missing:
        raise ValueError(f"这些考点没有{what}：{', '.join(missing)}")
    if unknown:
        raise ValueError(f"{key} 里有题库没有的考点：{', '.join(unknown)}")
    return written


def topic_tree(spec: dict) -> list | None:
    """
    domain › 分组 › topic 的展示树。

    题目只挂叶子 topic；「分组」不是标签，选中它 = 展开成它下面那几个 topic 去查，
    分组正确率由应用层把这几个 topic 加起来。
    为什么不给 tag 加 parent_id：topic 只在部分题库里构成树 —— AWS 的服务横跨多个
    考纲域，根本不是树；而且那会多出第四种 tag 角色，前后端每个按 type 分支的地方都要认识它。

    来源是 spec 的封闭词表 topic_vocabulary（field = 所属 domain，major = 分组）。
    词表里有、题目没用到的 topic 照样列出 —— 树描述的是考纲，不是题目分布。
    没有词表、或词表不带 major 的题库 ⇒ None，界面平铺。
    """
    vocab = spec.get("topic_vocabulary") or []
    if not vocab or not all(v.get("major") for v in vocab):
        return None
    tree: dict[str, dict[str, list[str]]] = {}
    for v in sorted(vocab, key=lambda v: v["id"]):
        tree.setdefault(f"domain-{v['field']}", {}).setdefault(v["major"], []).append(v["name"])
    return [{"domain": d, "groups": [{"name": g, "topics": ts} for g, ts in groups.items()]}
            for d, groups in tree.items()]


def topic_families(spec: dict, spec_dir: Path) -> tuple[list | None, dict | None]:
    """
    topic 的「大类」与短名。大类与 topic_tree 是两回事：
    树挂在考纲域下（IPA），大类不属于任何域 —— AWS 的服务横跨多个考纲域，只能这样分。

    来源是 spec 的 topic_families：一个相对 spec 目录的文件路径（AWS 两个题库共用一份）。
    没有 ⇒ 都是 None，界面不分大类。
    """
    ref = spec.get("topic_families")
    if not ref:
        return None, None
    doc = json.loads((spec_dir / ref).read_text(encoding="utf-8"))
    families, short_names = doc["families"], doc.get("short_names")
    # 短名按考点的名字对：写错一个字就永远用不上，而界面上看不出来，所以组装时就拦下
    known = {t for f in families for t in f["topics"]}
    unknown = sorted(set(short_names or {}) - known)
    if unknown:
        raise ValueError(f"short_names 里有大类表里没有的考点：{', '.join(unknown)}")
    return families, short_names
