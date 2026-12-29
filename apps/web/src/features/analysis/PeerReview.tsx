import Link from "next/link";
import { useEffect, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import type { Report } from "@/types/api";

const labels = { REFERENCE: "引用", CONFLICT: "潜在冲突", UNCERTAIN: "待确认" };
type Result = {
  checked: number;
  risks: {
    reportId: string;
    groupId: string;
    code: string;
    kind: keyof typeof labels;
    reason: string;
  }[];
};
export default function PeerReview({ report }: { report: Report }) {
  const { base, project, busy, run } = useProject();
  const [result, setResult] = useState<Result>();
  useEffect(() => {
    const dismiss = () => setResult(undefined);
    window.addEventListener("blur", dismiss);
    return () => window.removeEventListener("blur", dismiss);
  }, []);
  if (
    project.role === "Viewer" ||
    !["READY", "WAITING"].includes(report.status)
  )
    return null;
  return (
    <>
      <button
        type="button"
        disabled={busy}
        onClick={async () => {
          setResult(
            await run(() =>
              request<Result>(`/analyses/${report.id}/peers`, {}),
            ),
          );
        }}
      >
        核对同批提案
      </button>
      {result && (
        <div role="status">
          <p>
            已比对 {result.checked}{" "}
            份待核实或待审批的提案。未发布的内容仅供预览。
          </p>
          {result.checked > 0 && !result.risks.length && (
            <p>本地规则未发现冲突或引用，请人工核对。</p>
          )}
          {result.risks.map((r) => (
            <article key={r.reportId}>
              <Link href={base + "/analyses/" + r.reportId}>
                {r.groupId} · {r.code} · {labels[r.kind]}
              </Link>
              <p>{r.reason}</p>
              <blockquote>
                {
                  project.reports.find((item) => item.id === r.reportId)
                    ?.proposedDescription
                }
              </blockquote>
            </article>
          ))}
        </div>
      )}
    </>
  );
}
