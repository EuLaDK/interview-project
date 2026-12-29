import Link from "next/link";
import ChangedText from "@/components/ChangedText";
import { useProject } from "@/components/layout/ProjectLayout";
import type { Report } from "@/types/api";
import { approveGroup } from "./api";

export default function GroupReview({ report }: { report: Report }) {
  const { base, run, busy, project } = useProject();
  const group = report.groups[0];
  if (!group) return null;
  return (
    <>
      <h2>
        执行组 {group.id} · {group.changes.length} 条需求 ·{" "}
        {report.status === "WAITING"
          ? "等待答复"
          : report.status === "REJECTED"
            ? "未生效"
            : report.status === "APPLIED"
              ? "已发布"
              : "待批准"}
      </h2>
      {group.changes.map((change) => (
        <article
          key={change.resourceId}
          aria-label={`${change.resourceId} 发布差异`}
        >
          <Link
            href={`${base}/requirements/${change.resourceId}?version=${change.baseVersion}`}
          >
            {change.resourceId} · v{change.baseVersion}
          </Link>
          {" → "}
          {report.status !== "APPLIED" && "拟发布 "}v{change.baseVersion + 1}
          {change.before === change.after ? (
            <>
              <p>草稿 → 确认发布</p>
              <ins>{change.after}</ins>
            </>
          ) : (
            <>
              <ChangedText before={change.before} after={change.after} />
              <details>
                <summary>查看修改前后全文</summary>
                <p className="revision-change">修改前 · {change.before}</p>
                <p className="revision-change">修改后 · {change.after}</p>
              </details>
            </>
          )}
        </article>
      ))}
      {report.status === "READY" &&
        ["Owner", "Admin"].includes(project.role) && (
          <button
            type="button"
            className="primary"
            disabled={busy}
            onClick={() => run(() => approveGroup(report.id, group.version))}
          >
            批准并发布 {group.changes.length} 条需求
          </button>
        )}
    </>
  );
}
