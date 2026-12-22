import { useProject } from "@/components/layout/ProjectLayout";
import type { Task } from "@/types/api";

// 用现有排期做输入建议，允许直接录入新的迭代和发布版本。
export default function ScheduleFields({ task }: { task: Task | undefined }) {
  const { project } = useProject();
  return (
    <div className="row">
      {(["iteration", "targetRelease"] as const).map((key) => (
        <label key={key} style={{ flex: 1 }}>
          {key === "iteration" ? "迭代名称" : "目标发布版本"}
          <input
            name={key}
            maxLength={64}
            list={key}
            defaultValue={task?.[key]}
            placeholder={key === "iteration" ? "例如 第一轮" : "例如 v1.2"}
          />
          <datalist id={key}>
            {Array.from(
              new Set(project.tasks.map((t) => t[key]).filter(Boolean)),
            ).map((value) => (
              <option key={value} value={value} />
            ))}
          </datalist>
        </label>
      ))}
    </div>
  );
}
