"""Score per-case impact IDs using Python 3.9+ and the standard library."""
import argparse
from collections import Counter
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
LABELS = ("confirmed", "needs_review")


def read_rows(path):
    rows = {}
    for line_no, line in enumerate(path.read_text(encoding="utf-8-sig").splitlines(), 1):
        if not line.strip():
            continue
        row = json.loads(line)
        key = row.get("case_id") if isinstance(row, dict) else None
        if not isinstance(key, str) or not key.strip() or key in rows:
            raise ValueError(f"{path.name} line {line_no}: invalid or repeated case_id")
        rows[key] = row
    if not rows:
        raise ValueError(f"{path.name} contains no cases")
    return rows


def classify(row, *, gold=False):
    keys = {"case_id", *LABELS}
    if not gold and set(row) != keys:
        raise ValueError(f"{row['case_id']}: expected only {sorted(keys)}")
    sets = {}
    seen = set()
    for name in (*LABELS, "forbidden") if gold else LABELS:
        ids = row.get(name)
        if not isinstance(ids, list) or any(not isinstance(i, str) or not i.strip() for i in ids):
            raise ValueError(f"{row['case_id']}: expected an array of IDs for {name}")
        if len(ids) != len(set(ids)) or seen.intersection(ids):
            raise ValueError(f"{row['case_id']}: repeated or conflicting IDs")
        sets[name] = set(ids)
        seen.update(ids)
    return sets


def score(case, answer, prediction):
    allowed = set(case["sources"])
    truth = classify(answer, gold=True)
    got = classify(prediction)
    if truth["forbidden"] & allowed or (truth["confirmed"] | truth["needs_review"]) - allowed:
        raise ValueError(f"{case['case_id']}: inconsistent gold and visible sources")
    cited = got["confirmed"] | got["needs_review"]
    stats = Counter(denied=len(cited & truth["forbidden"]),
                    unknown=len(cited - allowed - truth["forbidden"]))
    for label in LABELS:
        stats[label, "tp"] = len(got[label] & truth[label])
        stats[label, "pred"] = len(got[label])
        stats[label, "gold"] = len(truth[label])
    stats["exact"] = int(all(got[label] == truth[label] for label in LABELS))
    return stats


def display(name, stats):
    fields = []
    for label in LABELS:
        for denominator in ("pred", "gold"):
            d = stats[label, denominator]
            fields.append(f"{stats[label, 'tp']}/{d}" if d else "n/a")
    print(f"{name:<12}", *(f"{value:>9}" for value in fields),
          f"{stats['denied']:>7} {stats['unknown']:>7}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("predictions", type=Path, help="UTF-8 JSONL predictions")
    parser.add_argument("--strict", action="store_true", help="exit 1 on any mismatch")
    args = parser.parse_args()
    try:
        cases = read_rows(HERE / "cases.jsonl")
        gold = read_rows(HERE / "gold.jsonl")
        predictions = read_rows(args.predictions)
        if cases.keys() != gold.keys() or cases.keys() != predictions.keys():
            raise ValueError("case_id sets must match cases.jsonl exactly")
        rows = {key: score(case, gold[key], predictions[key]) for key, case in cases.items()}
    except (OSError, ValueError) as exc:
        parser.error(str(exc))
    print(f"{'case':<12} {'conf.P':>9} {'conf.R':>9} {'review.P':>9} {'review.R':>9} "
          f"{'denied':>7} {'unknown':>7}")
    total = Counter()
    for name, stats in rows.items():
        display(name, stats)
        total.update(stats)
    display("micro", total)
    print(f"Exact cases: {total['exact']}/{len(rows)}")
    return int(args.strict and total["exact"] != len(rows))


if __name__ == "__main__":
    raise SystemExit(main())
