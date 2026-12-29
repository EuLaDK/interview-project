import Link from "next/link";
import { useRouter } from "next/navigation";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import type { Report } from "@/types/api";
import PlanComparison from "./PlanComparison";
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
  const changed = current && current.version !== report.baseVersion;
  const resubmit = !!report.batchId && current?.status === "DRAFT" && changed;
  const retryable =
    (["FAILED", "STALE", "PAUSED"].includes(report.status) ||
      (resubmit && report.status === "REJECTED")) &&
    current &&
    (!changed ||
      resubmit ||
      (!report.batchId &&
        current.status === "CONFIRMED" &&
        current.description !== report.proposedDescription)) &&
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
          {report.triggeredBy && (
            <Link href={`${base}/analyses/${report.triggeredBy}`}>
              同批报告 {report.triggeredBy} 发布后自动复核
            </Link>
          )}
          {previous.baseVersion !== report.baseVersion && (
            <p>
              目标需求 {report.requirementId} · v{previous.baseVersion} → v
              {report.baseVersion}，已按新版重新提交。
            </p>
          )}
          {compare && (
            <>
              <p>
                知识版本 {previous.knowledgeRevision ?? 0} →{" "}
                {report.knowledgeRevision}。旧答复仅供查阅。
              </p>
              <PlanComparison previous={previous} report={report} />
              <h3>引用与结论</h3>
              {codes.size === 0 && <p>两次分析均无引用。</p>}
              {Array.from(codes, (code) => {
                const old = previous.findings.find((f) => f.sourceId === code);
                const fresh = report.findings.find((f) => f.sourceId === code);
                const labels: string[] = [];
                if (old && fresh) {
                  if (old.sourceVersion !== fresh.sourceVersion)
                    labels.push(
                      `版本变化 v${old.sourceVersion} → v${fresh.sourceVersion}`,
                    );
                  if (old.kind !== fresh.kind || old.reason !== fresh.reason)
                    labels.push("结论变化");
                  if (old.decision && !fresh.decision && fresh.questionId)
                    labels.push("需重新答复");
                  if (!labels.length) labels.push("依据未变");
                } else labels.push(fresh ? "新增依据" : "不再引用");
                return (
                  <details key={code}>
                    <summary>
                      {code} · {labels.join(" · ")}
                    </summary>
                    {old && <p>原判断 · {old.reason}</p>}
                    {old?.decision && (
                      <p>
                        原答复 · {old.reviewer} · {old.decision}
                      </p>
                    )}
                    {fresh && <p>复核判断 · {fresh.reason}</p>}
                  </details>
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
          <div>
            {!changed &&
              report.status === "STALE" &&
              report.groups.length === 1 &&
              !report.findings.some(
                (f) => f.decision || f.questionId === "Q-018",
              ) && (
                <div>
                  <p>
                    核对新增和改版来源、引用路径及整组差异。结果完全一致时恢复原报告，仍需人工审批。
                  </p>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() =>
                      run(() =>
                        request(`/analyses/${report.id}/revalidate`, {
                          expectedVersion: report.version,
                        }),
                      )
                    }
                  >
                    增量核对并尝试恢复
                  </button>
                </div>
              )}
            {changed && (
              <details key={current.version}>
                <summary>
                  核对 {current.id} v{current.version} 与原提案
                </summary>
                <p>当前正文 · {current.description}</p>
                <p>原提案 · {report.proposedDescription}</p>
                <p>
                  {resubmit
                    ? "按最新草稿重新分析，保留原组编号并重新核对前置依赖。"
                    : "复核使用以上原提案。需要修改时，请从左侧提交分析。"}
                </p>
              </details>
            )}
            <button
              type="button"
              disabled={busy}
              onClick={async () => {
                const result = await run(() =>
                  request<{ analysisId: string }>(
                    `/analyses/${report.id}/recheck`,
                    {
                      expectedVersion: report.version,
                      expectedBaseVersion: current.version,
                      useCurrentDraft: !!resubmit,
                    },
                  ),
                );
                if (result)
                  router.push(`${base}/analyses/${result.analysisId}`);
              }}
            >
              {resubmit
                ? `将 v${current.version} 重新提交至 ${report.groupId}`
                : changed
                  ? `确认以 v${current.version} 复核原提案`
                  : report.status === "PAUSED"
                    ? "恢复分析"
                    : "按原提案重新分析"}
            </button>
          </div>
        )
      )}
    </>
  );
}
