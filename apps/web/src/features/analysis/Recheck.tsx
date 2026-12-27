import Link from "next/link";
import { useRouter } from "next/navigation";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import type { Report } from "@/types/api";
import RevisionHistory from "./RevisionHistory";

export default function Recheck({ report }: { report: Report }) {
  const { base, project, busy, run } = useProject();
  const router = useRouter();
  const previous = project.reports.find(
    (item) => item.id === report.previousReport,
  );
  const next = project.reports.find(
    (item) => item.previousReport === report.id,
  );
  const current = project.requirements[report.requirementId];
  const retryable =
    ["FAILED", "STALE"].includes(report.status) &&
    current?.version === report.baseVersion &&
    project.role !== "Viewer";
  // 引用版本变化与风险变化分开核对。不能把旧问题的人工决定自动带到新报告。
  const compare = previous && report.groups.length > 0;
  const codes = new Set(
    [...(previous?.findings ?? []), ...report.findings].map((f) => f.sourceId),
  );
  return (
    <>
      {previous && (
        <article>
          {compare && (
            <p>
              重新检查 {report.checkedSources} 条来源 · 复用{" "}
              {report.reusedSources} 条未变化来源 · 重新核对全部引用路径
            </p>
          )}
          <Link href={`${base}/analyses/${previous.id}`}>
            原报告 · {previous.id}
          </Link>
          {compare && (
            <>
              <p>
                知识版本 {previous.knowledgeRevision ?? 0} →{" "}
                {report.knowledgeRevision}。旧答复仅供查阅。
              </p>
              {codes.size === 0 && <p>两次分析均无引用。</p>}
              {Array.from(codes, (code) => {
                const old = previous.findings.find((f) => f.sourceId === code);
                const fresh = report.findings.find((f) => f.sourceId === code);
                const change = !old
                  ? "新增依据"
                  : !fresh
                    ? "不再引用"
                    : old.sourceVersion !== fresh.sourceVersion
                      ? `版本变化 v${old.sourceVersion} → v${fresh.sourceVersion}`
                      : old.kind !== fresh.kind || old.reason !== fresh.reason
                        ? "结论变化"
                        : "依据未变";
                return (
                  <p key={code}>
                    {code} · {change}
                  </p>
                );
              })}
            </>
          )}
        </article>
      )}
      {report.status === "STALE" && (
        <RevisionHistory key={report.id} report={report} />
      )}
      {next ? (
        <Link href={`${base}/analyses/${next.id}`}>
          查看复核报告 · {next.id}
        </Link>
      ) : (
        retryable && (
          <button
            type="button"
            disabled={busy}
            onClick={async () => {
              const result = await run(() =>
                request<{ analysisId: string }>(
                  `/analyses/${report.id}/recheck`,
                  { expectedVersion: report.version },
                ),
              );
              if (result) router.push(`${base}/analyses/${result.analysisId}`);
            }}
          >
            按原提案重新分析
          </button>
        )
      )}
    </>
  );
}
