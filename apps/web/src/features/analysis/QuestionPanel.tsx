import { useProject } from "@/components/layout/ProjectLayout";
import type { Report } from "@/types/api";
import { answerQuestion } from "./api";

export default function QuestionPanel({ report }: { report: Report }) {
  const { run, busy, project } = useProject();
  if (!["Owner", "Admin"].includes(project.role))
    return <p>等待项目负责人或管理员答复。</p>;
  const pending = report.findings.filter(
    (item) => item.questionId && !item.decision,
  );
  const item = pending[0];
  const question = item?.questionId;
  if (!question || !item) return null;
  if (question !== "Q-018")
    return (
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
        <h2>
          待处理 {pending.length} 项 · {item.sourceId}
        </h2>
        <p>{item.reason}</p>
        <label>
          处理意见
          <textarea
            name="decision"
            required
            maxLength={2000}
            placeholder="说明如何处理，或为什么无需修改关联需求"
          />
        </label>
        <p>答复会记录在报告中。本次只发布目标需求，关联需求需另行变更。</p>
        <button disabled={busy} className="primary">
          记录决定
        </button>
      </form>
    );
  return (
    <button
      disabled={busy}
      className="primary"
      onClick={() =>
        run(() => answerQuestion(report, question, "每次重发时都生成新链接。"))
      }
    >
      确认每次重发都生成新链接
    </button>
  );
}
