"""逐行调用本机普通提案分析接口。评分器单独运行，分析阶段无需加载人工标注。"""

import json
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
    with urlopen(request, timeout=8) as response:
        findings = json.load(response)
    for item in findings:
        if item["sourceId"] not in case["sources"] or item["quote"] != case["sources"][item["sourceId"]]:
            raise ValueError(f"{case['case_id']} 返回不可见来源或引文不符")
    return {
        "case_id": case["case_id"],
        "confirmed": [item["sourceId"] for item in findings if item["kind"] == "CONFLICT"],
        "needs_review": [item["sourceId"] for item in findings if item["kind"] == "UNCERTAIN"],
    }


if __name__ == "__main__":
    cases = (HERE / "cases.jsonl").read_text(encoding="utf-8-sig").splitlines()
    predictions = [json.dumps(predict(json.loads(line)), ensure_ascii=False) for line in cases if line.strip()]
    (HERE / "predictions.local.jsonl").write_text("\n".join(predictions) + "\n", encoding="utf-8")
