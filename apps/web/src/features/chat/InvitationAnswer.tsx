import Link from "next/link";
import type { Project } from "@/types/api";

export default function InvitationAnswer({
  question,
  project,
  base,
}: {
  question: string;
  project: Project;
  base: string;
}) {
  const current = project.requirements["REQ-008"];
  const reminder = project.requirements["REQ-015"];
  if (!current) return <p>找不到当前邀请规则。</p>;
  const reports = project.reports.filter(
    (item) => item.requirementId === current.id,
  );
  const pending = reports.findLast(
    (item) =>
      item.baseVersion === current.version &&
      ["WAITING", "READY"].includes(item.status),
  );
  // 后续提案的时限尚未生效。用当前版本反查真正发布它的报告，避免混用两次审批的依据。
  const approved = reports.findLast(
    (item) =>
      item.status === "APPLIED" && item.baseVersion + 1 === current.version,
  );
  const finding = approved?.findings.find(
    (item) => item.sourceId === "REQ-015",
  );
  const changed = approved?.groups.some((group) =>
    group.changes.some((change) => change.resourceId === "REQ-015"),
  );
  const stillApplies =
    finding &&
    reminder &&
    reminder.version === finding.sourceVersion + (changed ? 1 : 0);
  const resend = /重发|提醒|冲突/.test(question);
  return (
    <>
      <p>当前规则为「{current.description}」</p>
      <Link
        href={`${base}/requirements/${current.id}?version=${current.version}`}
      >
        REQ-008 · v{current.version} 当前规则
      </Link>
      {resend && reminder && (
        <>
          <p>现行重发规则为「{reminder.description}」</p>
          <Link
            href={`${base}/requirements/${reminder.id}?version=${reminder.version}`}
          >
            REQ-015 · v{reminder.version} 当前重发规则
          </Link>
          {stillApplies && (
            <>
              <p>{finding.reason}</p>
              <Link
                href={`${base}/requirements/REQ-015?version=${finding.sourceVersion}`}
              >
                REQ-015 · v{finding.sourceVersion} 重发依据
              </Link>
            </>
          )}
        </>
      )}
      {approved && (
        <>
          <Link href={`${base}/analyses/${approved.id}`}>
            分析报告 · {approved.id}
          </Link>
          <Link href={`${base}/decisions#${approved.id}`}>
            审批记录 · R-{approved.id}
          </Link>
        </>
      )}
      {pending && (
        <article>
          <b>待处理提案 · 尚未生效</b>
          <p>{pending.proposedDescription}</p>
          <Link href={`${base}/analyses/${pending.id}`}>
            查看待处理报告 · {pending.id}
          </Link>
        </article>
      )}
    </>
  );
}
