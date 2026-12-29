"""逐行调用本机普通提案分析接口。评分器单独运行，分析阶段无需加载人工标注。"""

import json
from time import perf_counter
import hashlib
from pathlib import Path
from urllib.request import Request, urlopen

HERE = Path(__file__).resolve().parent


def predict(case):
    # 每次请求只打包当前可见来源。历史版本和不同受众的数据不能合并。
    payload = {
        "target": case["change"]["id"],
        "proposedDescription": case["change"]["proposed"],
        "sources": case["sources"],
        "invitation": False,
    }
    request = Request("http://127.0.0.1:8000/analyze", data=json.dumps(payload).encode(),
                      headers={"Content-Type": "application/json"})
    start = perf_counter()
    with urlopen(request, timeout=8) as response:
        findings = json.load(response)
    duration = perf_counter() - start
    seen = set()
    for item in findings:
        if item["kind"] not in ("CONFLICT", "UNCERTAIN", "REFERENCE") or item["sourceId"] in seen:
            raise ValueError(f"{case['case_id']} 未知分类或来源重复")
        seen.add(item["sourceId"])
        if item["sourceId"] not in case["sources"] or item["quote"] != case["sources"][item["sourceId"]]:
            raise ValueError(f"{case['case_id']} 返回不可见来源或引文不符")
    return {
        "case_id": case["case_id"],
        "confirmed": [item["sourceId"] for item in findings if item["kind"] == "CONFLICT"],
        "needs_review": [item["sourceId"] for item in findings if item["kind"] == "UNCERTAIN"],
    }, {"case": case["case_id"], "durationMs": round(duration * 1000, 3),
        "costMicros": 0, "visible": len(case["sources"]), "citations": len(seen)}


if __name__ == "__main__":
    cases = (HERE / "cases.jsonl").read_text(encoding="utf-8-sig").splitlines()
    predictions, metrics = [], []
    for line in cases:
        if line.strip():
            result, measurement = predict(json.loads(line))
            predictions.append(json.dumps(result, ensure_ascii=False))
            metrics.append(measurement)
    rules = HERE.parent / "services/ai/app/agents/impact/rules.py"
    report = {"engine": "local-rules", "rulesFileDigest": hashlib.sha256(rules.read_bytes()).hexdigest(),
              "caseDigest": hashlib.sha256((HERE / "cases.jsonl").read_bytes()).hexdigest(),
              "samples": metrics}
    (HERE / "impact.local.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    (HERE / "predictions.local.jsonl").write_text("\n".join(predictions) + "\n", encoding="utf-8")
