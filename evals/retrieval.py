"""固定同一批可见来源，对比候选召回效果。计时只包含本地排序。"""
import json
import sys
from pathlib import Path
from time import perf_counter

here = Path(__file__).resolve().parent
sys.path.insert(0, str(here.parent / "services" / "ai"))
from app.retrieval import Search, rank


def load(name):
    return [json.loads(line) for line in (here / name).read_text(encoding="utf-8-sig").splitlines() if line]


def compare():
    cases = load("cases.jsonl")
    gold = {row["case_id"]: row for row in load("gold.jsonl")}
    # 补一组没有字面重叠的引用，单独覆盖关系扩展。受限节点不在来源集。
    cases.append({"case_id": "graph", "change": {"proposed": "批量导入"},
                  "sources": {"REQ-001": "批量导入", "REQ-002": "查阅 [REQ-001] [REQ-003]"}})
    gold["graph"] = {"confirmed": ["REQ-001"], "needs_review": ["REQ-002"], "forbidden": ["REQ-003"]}
    for mode in ("keyword", "vector", "hybrid"):
        hits = total = relevant = 0
        elapsed = 0
        for case in cases:
            target = gold[case["case_id"]]
            search = Search(query=case["change"]["proposed"], sources=case["sources"], mode=mode, limit=3)
            start = perf_counter()
            found = {row["code"] for row in rank(search)}
            elapsed += perf_counter() - start
            expected = set(target["confirmed"] + target["needs_review"])
            if found - case["sources"].keys() or found.intersection(target["forbidden"]):
                raise ValueError("检索越界")
            hits += len(found & expected)
            total += len(found)
            relevant += len(expected)
        print(f"{mode}: cases={len(cases)} hits={hits} returned={total} relevant={relevant} "
              f"precision={hits/max(total,1):.3f} recall={hits/relevant:.3f} elapsed={elapsed*1000:.2f}ms cost=0")


if __name__ == "__main__":
    compare()
