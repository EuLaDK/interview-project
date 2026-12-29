import { useProject } from "@/components/layout/ProjectLayout";
import type { Report } from "@/types/api";
import { returnGroup } from "./api";

export default function ReturnProposal({ report }: { report: Report }) {
  const { project, run, busy } = useProject();
  const group = report.groups[0];
  if (!group || !["Owner", "Admin"].includes(project.role)) return null;
  return (
    <details>
      <summary>退回修改</summary>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          const reason = String(
            new FormData(event.currentTarget).get("reason"),
          ).trim();
          run(() => returnGroup(report.id, group.id, group.version, reason));
        }}
      >
        <label>
          退回理由
          <textarea
            name="reason"
            maxLength={2000}
            required
            placeholder="说明需要补充的依据或调整内容"
          />
        </label>
        <p>退回后保留本次报告，修改后需重新送审。</p>
        <button type="submit" className="primary" disabled={busy}>
          确认退回
        </button>
      </form>
    </details>
  );
}
