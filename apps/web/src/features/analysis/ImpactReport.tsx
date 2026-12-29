"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useProject } from "@/components/layout/ProjectLayout";
import GroupReview from "@/features/approvals/GroupReview";
import ReturnProposal from "@/features/approvals/ReturnProposal";
import ChangeProposal from "./ChangeProposal";
import QuestionPanel from "./QuestionPanel";
import Recheck from "./Recheck";

export const labels = {
  QUEUED: "等待分析",
  RUNNING: "分析中",
  FAILED: "分析失败",
  WAITING: "待核实",
  READY: "待审批",
  APPLIED: "已发布",
  STALE: "已失效",
  REJECTED: "已退回",
};

export default function ImpactReport({ analysisId }: { analysisId: string }) {
  const { base, project } = useProject();
  const reports = [...project.reports].reverse();
  const report = reports.find((item) => item.id === analysisId);
  const query = useSearchParams();
  const target = report?.requirementId || query.get("target") || undefined;
  return (
    <>
      <h1>影响分析</h1>
      <div className="columns">
        <section>
          <ChangeProposal
            key={report?.id || target || "new"}
            target={target}
            initial={report?.proposedDescription}
          />
          {reports.length > 0 && <h2>分析记录</h2>}
          {reports.map((item) => (
            <Link
              key={item.id}
              href={base + "/analyses/" + item.id}
              aria-current={report?.id === item.id ? "page" : undefined}
            >
              {item.id} · {labels[item.status]}
            </Link>
          ))}
        </section>
        <section>
          {!report ? (
            <h2>
              {analysisId === "new" ? "选择分析记录或提交提案" : "未找到报告"}
            </h2>
          ) : (
            <>
              <small>
                {report.id} · v{report.version} · {labels[report.status]}
              </small>
              <h2>{report.proposedDescription}</h2>
              {["APPLIED", "REJECTED"].includes(report.status) && (
                <Link href={`${base}/decisions#${report.id}`}>
                  {report.status === "APPLIED" ? "发布" : "退回"}回执 · R-
                  {report.id}
                </Link>
              )}
              {report.submittedBy && report.submittedAt && (
                <p>
                  {report.previousReport ? "复核发起人" : "提案人"} ·{" "}
                  {report.submittedBy} ·{" "}
                  {new Date(report.submittedAt).toLocaleString()}
                </p>
              )}
              <Recheck report={report} />
              {["READY", "WAITING"].includes(report.status) && (
                <Link
                  href={`${base}/graph?code=${report.requirementId}&version=${report.baseVersion}&preview=${report.id}`}
                >
                  预览关系变化
                </Link>
              )}
              <p>
                <Link
                  href={`${base}/requirements/${report.requirementId}?version=${report.baseVersion}`}
                >
                  查看提案依据 · {report.requirementId} v{report.baseVersion}
                </Link>
                {report.knowledgeRevision > 0 &&
                  ` · 项目知识版本 ${report.knowledgeRevision}`}
                {report.checkedRevision &&
                  ` · 已核对至版本 ${report.checkedRevision}`}
              </p>
              {report.revalidations?.map((entry) => (
                <p key={entry.version}>
                  {entry.by} 于 {new Date(entry.at).toLocaleString("zh-CN")}{" "}
                  核对后恢复本报告。 报告 v{entry.version} · 知识修订{" "}
                  {entry.from} → {entry.to} · 重新检查 {entry.checked}{" "}
                  条来源，复用 {entry.reused} 条。
                </p>
              ))}
              {["QUEUED", "RUNNING"].includes(report.status) && (
                <p role="status">
                  正在核对影响范围，可以关闭页面，稍后从分析记录继续查看。
                </p>
              )}
              {report.status === "FAILED" && (
                <p role="alert">{report.error} 可使用左侧提案重新提交分析。</p>
              )}
              {report.findings.map((item) => (
                <article key={item.sourceId}>
                  <small className={item.kind}>
                    {item.kind === "REFERENCE"
                      ? "关联引用"
                      : item.kind === "CONFLICT"
                        ? "明确冲突"
                        : item.kind === "UNCERTAIN"
                          ? "待核实"
                          : "已澄清"}
                  </small>
                  <p>{item.reason}</p>
                  {item.decision && (
                    <p>
                      处理决定 · {item.reviewer} · {item.decision}
                    </p>
                  )}
                  <details>
                    <summary>
                      原文 · {item.sourceId} v{item.sourceVersion}
                    </summary>
                    <p>{item.quote}</p>
                    <Link
                      href={`${base}/requirements/${item.sourceId}?version=${item.sourceVersion}`}
                    >
                      打开该修订版 →
                    </Link>
                  </details>
                </article>
              ))}
              <QuestionPanel
                key={`questions-${report.id}-${project.email}`}
                report={report}
              />
              {report.status === "REJECTED" && (
                <article>
                  <b>{report.returnedBy} 已退回</b>
                  <p>{report.returnReason}</p>
                  <Link href={`${base}/requirements/${report.requirementId}`}>
                    查看需求并修改
                  </Link>
                </article>
              )}
              {["WAITING", "READY", "APPLIED", "REJECTED"].includes(
                report.status,
              ) && <GroupReview report={report} />}
              {["READY", "WAITING"].includes(report.status) && (
                <ReturnProposal key={report.id} report={report} />
              )}
              {report.status === "STALE" && (
                <p role="alert">
                  需求或项目资料已更新，此报告不能再发布。请对照原版本与左侧当前内容，核对提案后重新提交分析。原审批意见不会自动沿用。
                </p>
              )}
            </>
          )}
        </section>
      </div>
    </>
  );
}
