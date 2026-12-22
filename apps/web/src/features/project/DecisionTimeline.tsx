"use client";

import Link from "next/link";
import { useProject } from "@/components/layout/ProjectLayout";

export default function DecisionTimeline() {
  const { base, project } = useProject();
  const records = project.reports
    .filter((item) => ["APPLIED", "REJECTED"].includes(item.status))
    .sort(
      (left, right) =>
        Date.parse(right.approvedAt || right.returnedAt || "") -
        Date.parse(left.approvedAt || left.returnedAt || ""),
    );
  return (
    <>
      <h1>决策记录</h1>
      {!records.length && <p>暂无发布记录。待审批提案可在影响分析中查看。</p>}
      {records.map((report) => (
        <section key={report.id} id={report.id}>
          <small>
            {report.status === "APPLIED" ? "已发布" : "已退回"} · R-{report.id}
          </small>
          <h2>{report.proposedDescription}</h2>
          {report.returnedAt ? (
            <p>
              {report.returnedBy} ·{" "}
              {new Date(report.returnedAt).toLocaleString()} ·{" "}
              {report.returnReason}
            </p>
          ) : (
            <p>
              {report.approvedBy} ·{" "}
              {report.approvedAt &&
                new Date(report.approvedAt).toLocaleString()}
            </p>
          )}
          {report.findings
            .filter((item) => item.decision)
            .map((item) => (
              <p key={item.sourceId}>
                {item.sourceId} · {item.reviewer} · {item.decision}
              </p>
            ))}
          {report.findings.some(
            (item) => item.sourceId === "REQ-015" && item.kind !== "REFERENCE",
          ) && (
            <details open>
              <summary>为什么不能重发原链接？</summary>
              <p>
                {
                  report.findings.find((item) => item.sourceId === "REQ-015")
                    ?.reason
                }
              </p>
            </details>
          )}
          {report.status === "APPLIED" &&
            report.groups[0]?.changes.map((change) => (
              <Link
                key={change.resourceId}
                href={`${base}/requirements/${change.resourceId}?version=${change.baseVersion + 1}`}
              >
                {change.resourceId} · v{change.baseVersion} → v
                {change.baseVersion + 1}
              </Link>
            ))}
          <Link href={base + "/analyses/" + report.id}>查看分析依据 →</Link>
        </section>
      ))}
    </>
  );
}
