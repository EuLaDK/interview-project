"""本地检索基线。只接收 Go 已筛选的最新资料，不在检索层扩大受众。"""
import math
import re
from collections import Counter
from typing import Literal

from pydantic import BaseModel, Field


class SearchLink(BaseModel):
    source: str
    target: str
    kind: str


class Search(BaseModel):
    query: str = Field(min_length=1, max_length=300)
    sources: dict[str, str]
    mode: Literal["keyword", "vector", "hybrid"] = "hybrid"
    limit: int = Field(default=8, ge=1, le=50)
    project: str = ""
    versions: dict[str, int] = Field(default_factory=dict)
    links: list[SearchLink] | None = None


def visible_pairs(search: Search) -> list[tuple[str, str]]:
    # Go 明确传入空数组时没有可用关系。只有离线评测的旧样本允许从文字推断引用。
    if search.links is not None:
        pairs = {(link.source, link.target) for link in search.links}
    elif not search.project:
        pairs = {(code, target) for code, text in search.sources.items()
                 for target in re.findall(r"\[(REQ-\d+)\]", text)}
    else:
        return []
    return sorted((source, target) for source, target in pairs
                  if source != target and source in search.sources and target in search.sources)


def features(text: str) -> dict[str, int]:
    # 中文按相邻双字切分，英文、数字与需求编号保留完整，标点不跨边界拼接。
    counts = Counter()
    for part in re.findall(r"[\u4e00-\u9fff]+|[a-z]+-\d+|[a-z]+|\d+", text.lower()):
        if "\u4e00" <= part[0] <= "\u9fff" and len(part) > 1:
            counts.update(part[i:i + 2] for i in range(len(part) - 1))
        else:
            counts[part] += 1
    return dict(counts)


def rank(search: Search, cached: dict | None = None) -> list[dict]:
    sources = search.sources
    query = search.query.strip().lower()
    if not query:
        return []
    terms = features(query)
    vectors = {}
    df = Counter()
    for code, text in sources.items():
        # 缓存只保存词频。每次按当前可见集合重算文档频率，避免私有资料影响共享排序。
        vector = (cached or {}).get(code) or features(text)
        vectors[code] = vector
        df.update(vector.keys())

    def weighted(vector):
        weights = {t: (1 + math.log(n)) * (1 + math.log((1 + len(sources)) / (1 + df[t])))
                   for t, n in vector.items()}
        length = math.sqrt(sum(w * w for w in weights.values())) or 1
        return {t: w / length for t, w in weights.items()}

    q = weighted(terms)
    scores, via = {}, {}
    for code, vector in vectors.items():
        exact = query in sources[code].lower() or query == code.lower()
        keyword = len(terms.keys() & vector.keys()) / max(1, len(terms))
        doc = weighted(vector)
        cosine = sum(w * doc.get(t, 0) for t, w in q.items())
        score = {"keyword": keyword, "vector": cosine,
                 "hybrid": 0.4 * keyword + 0.6 * cosine}[search.mode]
        if exact or score:
            scores[code] = 1.0 if exact else score

    if search.mode == "hybrid":
        # 只从直接命中的节点扩展一跳，互引不会放大分值，未知和受限编号不进入图。
        seeds = scores.copy()
        for code, target in visible_pairs(search):
            for start, end in ((code, target), (target, code)):
                candidate = seeds.get(start, 0) * 0.55
                if candidate > scores.get(end, 0):
                    scores[end], via[end] = candidate, start
    order = sorted(scores, key=lambda code: (-scores[code], code))
    return [{"code": code, "score": round(scores[code], 6), "via": via.get(code, "")}
            for code in order[:search.limit]]
