import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import type { Task } from "@/types/api";
import ScheduleFields from "./ScheduleFields";

export const stages = ["待处理", "进行中", "已完成"];

export function saveTask(task: Task, expectedSourceVersion?: number) {
  const { id, version, title, code, assignee, dueDate, status, priority } =
    task;
  const body = {
    issueUrl: task.issueUrl,
    iteration: task.iteration,
    targetRelease: task.targetRelease,
    dependsOn: task.dependsOn,
    title,
    code,
    assignee,
    dueDate,
    status,
    priority,
    expectedVersion: version,
    expectedSourceVersion,
  };
  return request<{ id: number }>(
    id ? `/tasks/${id}` : "/tasks",
    body,
    id ? "PATCH" : "POST",
  );
}

export default function TaskEditor({
  task,
  close,
}: {
  task: Task;
  close: () => void;
}) {
  const { project, run, busy } = useProject();
  const [source, setSource] = useState({
    code: task.code,
    version: task.sourceVersion,
  });
  const linked = project.requirements[source.code];
  const changed = !!linked && linked.version !== source.version;
  const binding = !!source.code && task.code !== source.code;
  return (
    <section>
      <h2>{task.id ? `编辑任务 T-${task.id}` : "新建任务"}</h2>
      <form
        onSubmit={async (event) => {
          event.preventDefault();
          const data = new FormData(event.currentTarget);
          const values = Object.fromEntries(data);
          const saved = await run(() =>
            saveTask(
              {
                ...task,
                ...values,
                dependsOn: data.getAll("dependsOn").map(Number),
              },
              binding ? source.version : undefined,
            ),
          );
          if (saved) close();
        }}
      >
        <label>
          任务名称
          <input
            name="title"
            required
            maxLength={160}
            defaultValue={task.title}
          />
        </label>
        <div className="board">
          <label>
            负责人
            <select name="assignee" defaultValue={task.assignee}>
              <option value="">未分配</option>
              {project.members.map((email) => (
                <option key={email}>{email}</option>
              ))}
            </select>
          </label>
          <label>
            优先级
            <select name="priority" defaultValue={task.priority}>
              {["高", "中", "低"].map((priority) => (
                <option key={priority}>{priority}</option>
              ))}
            </select>
          </label>
          <label>
            状态
            <select name="status" defaultValue={task.status}>
              {stages.map((stage) => (
                <option key={stage}>{stage}</option>
              ))}
            </select>
          </label>
        </div>
        <label>
          截止日期
          <input name="dueDate" type="date" defaultValue={task.dueDate} />
        </label>
        <label>
          来源需求
          <select
            name="code"
            value={source.code}
            onChange={(event) => {
              const code = event.target.value;
              setSource({
                code,
                version:
                  code === task.code
                    ? task.sourceVersion
                    : (project.requirements[code]?.version ?? 0),
              });
            }}
          >
            <option value="">不关联</option>
            {Object.values(project.requirements).map((card) => (
              <option key={card.id} value={card.id}>
                {card.id} v
                {card.id === source.code ? source.version : card.version} ·{" "}
                {card.title}
              </option>
            ))}
          </select>
        </label>
        {changed && linked && (
          <div className="UNCERTAIN">
            <p>
              所选来源为 v{source.version}，当前 v{linked.version} ·{" "}
              {linked.description}
            </p>
            {binding ? (
              <button
                type="button"
                onClick={() =>
                  setSource({ code: linked.id, version: linked.version })
                }
              >
                确认关联 v{linked.version}
              </button>
            ) : (
              <p>修改任务保留原来源版本。</p>
            )}
          </div>
        )}
        <label>
          GitHub Issue 地址
          <input
            name="issueUrl"
            type="url"
            placeholder="https://github.com/owner/repo/issues/123"
            defaultValue={task.issueUrl ?? ""}
          />
          <small>留空解除关联。仅已配置 Webhook 的仓库可同步完成状态。</small>
        </label>
        <ScheduleFields task={task} />
        <fieldset>
          <legend>前置任务（可多选）</legend>
          {project.tasks
            .filter((item) => item.id !== task.id)
            .map((item) => (
              <label key={item.id} className="row">
                <input
                  type="checkbox"
                  name="dependsOn"
                  value={item.id}
                  defaultChecked={task.dependsOn.includes(item.id)}
                />
                T-{item.id} · {item.title} · {item.status}
              </label>
            ))}
          <small>全部前置任务完成后才能开始或完成此任务。</small>
        </fieldset>
        <div className="row">
          <button
            type="submit"
            className="primary"
            disabled={busy || (binding && changed)}
          >
            {task.id ? "保存修改" : "创建任务"}
          </button>
          <button type="button" onClick={close}>
            取消
          </button>
        </div>
      </form>
    </section>
  );
}
