import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import type { Report } from "@/types/api";
import { answerQuestion } from "./api";

export default function QuestionPanel({ report }: { report: Report }) {
  const { run, busy, project } = useProject();
  const [selected, setSelected] = useState("");
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const group = report.groups[0];
  const pending = report.findings.filter(
    (item) =>
      item.questionId &&
      group?.blockedBy.includes(item.questionId) &&
      !item.decision,
  );
  const item =
    pending.find((entry) => entry.questionId === selected) ?? pending[0];
  const question = item?.questionId;
  const savedDrafts = report.findings.map((entry) => {
    const id = entry.questionId;
    if (
      !id ||
      !drafts[id]?.trim() ||
      drafts[id]?.trim() === entry.decision ||
      (report.status === "WAITING" && group?.blockedBy.includes(id))
    )
      return null;
    return (
      <article key={id} aria-label={`${entry.sourceId} 未提交的意见`}>
        <p>该问题已处理或报告状态已变化。以下意见仅保留在本页，未提交。</p>
        <label>
          {entry.sourceId} · 我的原意见
          <textarea readOnly value={drafts[id]} />
        </label>
        <button
          type="button"
          onClick={() => setDrafts({ ...drafts, [id]: "" })}
        >
          清除此意见
        </button>
      </article>
    );
  });
  if (report.status !== "WAITING" || !group || !question || !item)
    return <>{savedDrafts}</>;
  return (
    <section aria-label="待决策事项">
      {savedDrafts}
      <h2>待决策 · {pending.length} 项</h2>
      <p>
        项目负责人或管理员答复全部问题后，执行组 {group.id}{" "}
        才能审批。答复不会直接发布需求。
      </p>
      {pending.length > 1 && (
        <label>
          选择待答问题
          <select
            value={question}
            disabled={busy}
            onChange={(event) => setSelected(event.target.value)}
          >
            {pending.map((entry) => (
              <option key={entry.questionId} value={entry.questionId}>
                {entry.sourceId} v{entry.sourceVersion} ·{" "}
                {entry.kind === "CONFLICT" ? "明确冲突" : "待核实"}
              </option>
            ))}
          </select>
        </label>
      )}
      <b>
        {item.sourceId} v{item.sourceVersion}
      </b>
      <p>{item.reason}</p>
      {["Owner", "Admin"].includes(project.role) &&
        (question !== "Q-018" ? (
          <form
            key={question}
            onSubmit={(event) => {
              event.preventDefault();
              const answer = String(
                new FormData(event.currentTarget).get("decision"),
              ).trim();
              run(() => answerQuestion(report, question, answer));
            }}
          >
            <label>
              处理意见
              <textarea
                name="decision"
                disabled={busy}
                value={drafts[question] ?? ""}
                onChange={(event) =>
                  setDrafts({ ...drafts, [question]: event.target.value })
                }
                required
                maxLength={2000}
                placeholder="说明如何处理，或为什么无需修改关联需求"
              />
            </label>
            <p>答复会记录在报告中。本次只发布目标需求，关联需求需另行变更。</p>
            <button
              type="submit"
              disabled={busy || !drafts[question]?.trim()}
              className="primary"
            >
              记录决定
            </button>
          </form>
        ) : (
          <button
            type="button"
            disabled={busy}
            className="primary"
            onClick={() =>
              run(() =>
                answerQuestion(report, question, "每次重发时都生成新链接。"),
              )
            }
          >
            确认每次重发都生成新链接
          </button>
        ))}
    </section>
  );
}
