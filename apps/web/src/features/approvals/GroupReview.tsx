import { useProject } from "@/components/layout/ProjectLayout";
import type { Report } from "@/types/api";
import { approveGroup } from "./api";

export default function GroupReview({ report }: { report: Report }) {
  const { run, busy, project } = useProject();
  const group = report.groups[0];
  if (!group) return null;
  return (
    <>
      <h2>
        执行组 G-1 · {group.changes.length} 条需求
        {report.status === "REJECTED" ? "未生效" : "同步生效"}
      </h2>
      {group.changes.map((change) => (
        <article key={change.resourceId}>
          <code>
            {change.resourceId} · v{change.baseVersion} → v
            {change.baseVersion + 1}
          </code>
          {change.before === change.after ? (
            <>
              <p>草稿 → 已确认</p>
              <ins>{change.after}</ins>
            </>
          ) : (
            <>
              <del>{change.before}</del>
              <ins>{change.after}</ins>
            </>
          )}
        </article>
      ))}
      {report.status === "READY" &&
        ["Owner", "Admin"].includes(project.role) && (
          <button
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
