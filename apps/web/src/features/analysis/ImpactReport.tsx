"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useProject } from "@/components/layout/ProjectLayout";
import GroupReview from "@/features/approvals/GroupReview";
import ReturnProposal from "@/features/approvals/ReturnProposal";
import ChangeProposal from "./ChangeProposal";
import { waitingForGroup } from "./groupStatus";
import PeerReview from "./PeerReview";
import QuestionPanel from "./QuestionPanel";
import Recheck from "./Recheck";

export const labels = {
  QUEUED: "等待分析",
  RUNNING: "分析中",
  PAUSED: "分析已暂停",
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
  const batch = report?.batchId
    ? [
        ...new Map(
          project.reports
            .filter((r) => r.batchId === report.batchId)
            .map((r) => [r.groupId, r]),
        ).values(),
      ]
    : [];
  const query = useSearchParams();
  const target = report?.requirementId || query.get("target") || undefined;
  return (
    <>
      <h1>影响分析</h1>
      {!!batch.length && (
        <section aria-label="本批执行组">
          {report && (
            <PeerReview
              key={
                report.id +
                batch
                  .map((item) => item.id + item.status + item.version)
                  .join("/")
              }
              report={report}
            />
          )}
          <h2>
            批次 {report?.batchId} · 已发布{" "}
            {batch.filter((r) => r.status === "APPLIED").length}/{batch.length}{" "}
            组
          </h2>
          {batch.map((item) => (
            <Link
              key={item.id}
              href={base + "/analyses/" + item.id}
              aria-current={item.id === analysisId ? "page" : undefined}
            >
              {item.groupId} · {project.requirements[item.requirementId]?.title}{" "}
              ·{" "}
              {waitingForGroup(item, reports)
                ? "等待前置组"
                : labels[item.status]}
              {item.prerequisites?.length
                ? " · 依赖 " + item.prerequisites.join("、")
                : " · 独立组"}
            </Link>
          ))}
        </section>
      )}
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
              {item.id} ·{" "}
              {waitingForGroup(item, reports)
                ? "等待前置组"
                : labels[item.status]}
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
                {report.id} · v{report.version} ·{" "}
                {waitingForGroup(report, reports)
                  ? "等待前置组"
                  : labels[report.status]}
              </small>
              <h2>{report.proposedDescription}</h2>
              {report.retireReason && <p>废弃理由 · {report.retireReason}</p>}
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
              {report.retryAt && (
                <p role="status">
                  {report.error} · 已尝试 {report.attempts}/3 次，将于{" "}
                  {new Date(report.retryAt).toLocaleTimeString("zh-CN")} 重试。
                </p>
              )}
              {report.status === "PAUSED" && (
                <p role="alert">
                  {report.error}。提案已保留。
                  {report.pauseReason === "BUDGET" ? (
                    project.role === "Owner" ? (
                      <Link href={base + "/settings#model-usage"}>
                        核对预算后恢复
                      </Link>
                    ) : (
                      "请联系项目负责人核对预算。"
                    )
                  ) : report.pauseReason === "POLICY" ? (
                    <Link href="/projects">核对团队策略与个人授权</Link>
                  ) : report.pauseReason === "BILLING" ? (
                    "请先核对上次调用的结算结果，避免重复付费。"
                  ) : (
                    "已达自动尝试上限。"
                  )}
                </p>
              )}
              {!report.retryAt &&
                ["QUEUED", "RUNNING"].includes(report.status) && (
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
