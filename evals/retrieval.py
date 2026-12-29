"""固定同一批可见来源，对比候选召回效果。计时只包含本地排序。"""
import json
import hashlib
import argparse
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
    results = []
    for mode in ("keyword", "vector", "hybrid"):
        details = []
        hits = total = relevant = 0
        elapsed = 0
        for case in cases:
            target = gold[case["case_id"]]
            search = Search(query=case["change"]["proposed"], sources=case["sources"], mode=mode, limit=3)
            start = perf_counter()
            ranked = rank(search)
            duration = perf_counter() - start
            elapsed += duration
            found = {row["code"] for row in ranked}
            expected = set(target["confirmed"] + target["needs_review"])
            if found - case["sources"].keys() or found.intersection(target["forbidden"]):
                raise ValueError("检索越界")
            if any(row["via"] and row["via"] not in case["sources"] for row in ranked):
                raise ValueError("检索路径越界")
            details.append({"case": case["case_id"], "ranking": ranked,
                            "missed": sorted(expected - found), "extra": sorted(found - expected),
                            "durationMs": round(duration * 1000, 4)})
            hits += len(found & expected)
            total += len(found)
            relevant += len(expected)
        print(f"{mode}: cases={len(cases)} hits={hits} returned={total} relevant={relevant} "
              f"precision={hits/max(total,1):.3f} recall={hits/relevant:.3f} elapsed={elapsed*1000:.2f}ms cost=0")
        results.append({"mode": mode, "hits": hits, "returned": total, "relevant": relevant,
                        "durationMs": round(elapsed * 1000, 4), "costMicros": 0, "cases": details})
    def digest(data):
        return hashlib.sha256(data).hexdigest()

    return {"caseDigest": digest(json.dumps(cases, sort_keys=True).encode()),
            "goldDigest": digest(json.dumps(gold, sort_keys=True).encode()),
            "rankerDigest": digest((here.parent / "services/ai/app/retrieval.py").read_bytes()),
            "limit": 3, "results": results}


def check_baseline(report, baseline):
    for key in ("caseDigest", "goldDigest", "limit"):
        if baseline[key] != report[key]:
            raise ValueError(f"{key} 不一致，请在同一批样本、标注和候选数上比较")
    actual = {result["mode"]: result for result in report["results"]}
    for mode, expected in baseline["modes"].items():
        result = actual[mode]
        errors = {row["case"]: row["missed"] for row in result["cases"] if row["missed"]}
        for key, missing in errors.items():
            new = set(missing) - set(expected["missed"].get(key, []))
            if new:
                raise ValueError(f"{mode} {key} 新增漏检 {sorted(new)}")
        if result["hits"] * expected["returned"] < expected["hits"] * result["returned"]:
            raise ValueError(f"{mode} 精确率低于回归基线")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--strict", action="store_true")
    args = parser.parse_args()
    report = compare()
    (here / "retrieval.local.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    if args.strict:
        check_baseline(report, json.loads((here / "retrieval.baseline.json").read_text(encoding="utf-8")))
