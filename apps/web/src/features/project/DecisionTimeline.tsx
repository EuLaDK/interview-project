"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";

function InterviewDecisions({ base }: { base: string }) {
  const [items, setItems] = useState<
    { code: string; author: string; createdAt: string; decision: string }[]
  >([]);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let active = true;
    request<typeof items>("/interview/decisions")
      .then((data) => {
        if (active) setItems(data);
      })
      .catch(() => {
        if (active) setFailed(true);
      });
    return () => {
      active = false;
    };
  }, []);
  useEffect(() => {
    function locate() {
      const id = window.location.hash.slice(1);
      if (
        id.startsWith("interview-") &&
        !items.some((item) => id === `interview-${item.code}`)
      )
        return;
      const target = document.getElementById(id);
      if (!target?.classList.contains("decision-entry")) return;
      target.focus({ preventScroll: true });
      target.scrollIntoView({ block: "center" });
    }
    locate();
    window.addEventListener("hashchange", locate);
    return () => window.removeEventListener("hashchange", locate);
  }, [items]);
  if (failed) return <p role="alert">访谈决策加载失败，请刷新重试。</p>;
  return (
    <>
      {items.map((item) => (
        <section
          key={item.code}
          id={`interview-${item.code}`}
          tabIndex={-1}
          className="decision-entry"
        >
          <small>
            访谈决策 · {item.author} ·{" "}
            {new Date(item.createdAt).toLocaleString()}
          </small>
          <p>{item.decision}</p>
          <Link href={base + "/requirements/" + item.code + "?version=1"}>
            {item.code} · 查看初始草稿
          </Link>
        </section>
      ))}
    </>
  );
}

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
      <InterviewDecisions key={base} base={base} />
      {!records.length && <p>暂无审批记录。待审批提案可在影响分析中查看。</p>}
      {records.map((report) => (
        <section
          key={report.id}
          id={report.id}
          tabIndex={-1}
          className="decision-entry"
        >
          <small>
            {report.status === "APPLIED" ? "已发布" : "已退回"} · R-{report.id}
          </small>
          <h2>{report.proposedDescription}</h2>
          {report.retireReason && <p>废弃理由 · {report.retireReason}</p>}
          {report.submittedBy && report.submittedAt && (
            <p>
              {report.previousReport ? "发起复核" : "提交提案"} ·{" "}
              {report.submittedBy} ·{" "}
              {new Date(report.submittedAt).toLocaleString()}
            </p>
          )}
          {report.returnedAt ? (
            <p>
              退回人 · {report.returnedBy} ·{" "}
              {new Date(report.returnedAt).toLocaleString()} ·{" "}
              {report.returnReason}
            </p>
          ) : (
            <p>
              审批人 · {report.approvedBy} ·{" "}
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
