import Link from "next/link";
import ChangedText from "@/components/ChangedText";
import { useProject } from "@/components/layout/ProjectLayout";
import type { Report } from "@/types/api";

function operations(report: Report) {
  return new Map(
    report.groups.flatMap((group) =>
      group.changes.map(
        (change) =>
          [change.resourceId, { ...change, group: group.id }] as const,
      ),
    ),
  );
}

export default function PlanComparison({
  previous,
  report,
}: {
  previous: Report;
  report: Report;
}) {
  const { base } = useProject();
  if (!previous.groups.length)
    return <p>原报告未形成执行组，无法比较发布范围。</p>;
  const before = operations(previous);
  const after = operations(report);
  const codes = new Set([...before.keys(), ...after.keys()]);
  return (
    <section aria-label="复核前后的发布范围">
      <h3>
        发布范围 · {before.size} → {after.size} 条需求
      </h3>
      {Array.from(codes, (code) => {
        const old = before.get(code);
        const next = after.get(code);
        const changes: string[] = [];
        if (old && next) {
          if (old.group !== next.group)
            changes.push(`执行组 ${old.group} → ${next.group}`);
          if (old.baseVersion !== next.baseVersion)
            changes.push(`起始版本 v${old.baseVersion} → v${next.baseVersion}`);
          if (old.before !== next.before) changes.push("原文变化");
          if (old.after !== next.after) changes.push("拟发布内容变化");
          if (!changes.length) changes.push("操作未变");
        } else changes.push(next ? "本次新增" : "本次不再修改");
        return (
          <details key={code}>
            <summary>
              {code} · {changes.join(" · ")}
            </summary>
            {old && (
              <Link
                href={`${base}/requirements/${code}?version=${old.baseVersion}`}
              >
                原报告依据 · v{old.baseVersion}
              </Link>
            )}
            {next && (
              <Link
                href={`${base}/requirements/${code}?version=${next.baseVersion}`}
              >
                复核依据 · v{next.baseVersion}
              </Link>
            )}
            {old && next && old.before !== next.before && (
              <>
                <p>两次分析的原文差异</p>
                <ChangedText before={old.before} after={next.before} />
              </>
            )}
            {old && next && old.after !== next.after ? (
              <>
                <p>两次拟发布内容的差异</p>
                <ChangedText before={old.after} after={next.after} />
              </>
            ) : (
              <p>
                {next ? "本次拟发布内容" : "原报告拟发布内容"} ·{" "}
                {next?.after ?? old?.after}
              </p>
            )}
          </details>
        );
      })}
    </section>
  );
}
