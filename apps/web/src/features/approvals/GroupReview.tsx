import Link from "next/link";
import ChangedText from "@/components/ChangedText";
import { useProject } from "@/components/layout/ProjectLayout";
import { pendingGroups } from "@/features/analysis/groupStatus";
import { request } from "@/lib/api/client";
import type { Report } from "@/types/api";
import { approveGroup } from "./api";

export default function GroupReview({ report }: { report: Report }) {
  const { base, run, busy, project } = useProject();
  const group = report.groups[0];
  if (!group) return null;
  const waiting = pendingGroups(report, project.reports);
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
              : waiting.length
                ? "等待前置组"
                : "待批准"}
      </h2>
      {report.reviewer && <p>待办接收人 · {report.reviewer}</p>}
      {["READY", "WAITING"].includes(report.status) &&
        ["Owner", "Admin"].includes(project.role) && (
          <details>
            <summary>转交执行组待办</summary>
            <p>
              仅接收人会收到待办。其他管理者仍可处理，接收人失去管理权限时恢复共同处理。
            </p>
            <form
              key={group.version}
              onSubmit={(event) => {
                event.preventDefault();
                const email = String(
                  new FormData(event.currentTarget).get("email") || "",
                ).trim();
                run(() =>
                  request(
                    `/analyses/${report.id}/groups/${group.id}/reviewer`,
                    { expectedVersion: group.version, email },
                    "PUT",
                  ),
                );
              }}
            >
              <label>
                接收人邮箱
                <input
                  name="email"
                  type="email"
                  defaultValue={report.reviewer || ""}
                  placeholder="留空恢复共同处理"
                />
              </label>
              <button disabled={busy} type="submit">
                保存待办接收人
              </button>
            </form>
          </details>
        )}
      {report.assignments?.length ? (
        <details>
          <summary>待办转交记录</summary>
          {report.assignments.map((item) => (
            <p key={item.at}>
              {new Date(item.at).toLocaleString()} · {item.by} →{" "}
              {item.to || "共同处理"}
            </p>
          ))}
        </details>
      ) : null}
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
          {report.retireReason ? (
            <p>正式需求 → 已废弃。原文和已有任务保留，不再作为现行需求检索。</p>
          ) : change.before === change.after ? (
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
      {!!waiting?.length && (
        <p role="status">等待前置组发布 · {waiting.join("、")}</p>
      )}
      {report.status === "READY" &&
        !waiting?.length &&
        ["Owner", "Admin"].includes(project.role) && (
          <button
            type="button"
            className="primary"
            disabled={busy}
            onClick={() =>
              run(() => approveGroup(report.id, group.id, group.version))
            }
          >
            {report.retireReason
              ? "批准废弃需求"
              : `批准并发布 ${group.changes.length} 条需求`}
          </button>
        )}
    </>
  );
}
