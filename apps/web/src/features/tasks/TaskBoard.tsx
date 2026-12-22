"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import type { Task } from "@/types/api";
import TaskEditor, { saveTask, stages } from "./TaskEditor";

export default function TaskBoard() {
  const { base, project, run, busy } = useProject();
  const [editing, setEditing] = useState<Task>();
  const [mine, setMine] = useState(false);
  const readOnly = project.role === "Viewer";
  const tasks = project.tasks.filter(
    (task) => !mine || task.assignee === project.email,
  );
  const blank = {
    id: 0,
    title: "",
    assignee: project.email,
    priority: "中",
    status: "待处理",
    dueDate: "",
    code: "",
    sourceVersion: 0,
    version: 0,
  };
  if (editing && !readOnly)
    return <TaskEditor task={editing} close={() => setEditing(undefined)} />;
  return (
    <>
      <div className="row">
        <h1>任务看板</h1>
        {!readOnly && (
          <button className="primary push" onClick={() => setEditing(blank)}>
            <Plus size={16} />
            新建任务
          </button>
        )}
      </div>
      <div className="filters">
        <button aria-pressed={!mine} onClick={() => setMine(false)}>
          全部任务
        </button>
        <button aria-pressed={mine} onClick={() => setMine(true)}>
          我的任务
        </button>
      </div>
      <div className="board">
        {stages.map((stage) => {
          const lane = tasks.filter((task) => task.status === stage);
          return (
            <section key={stage}>
              <h2>
                {stage}
                <small>{lane.length}</small>
              </h2>
              {!lane.length && <p>暂无任务</p>}
              {lane.map((task) => (
                <article key={task.id} id={"task-" + task.id}>
                  <div className="row">
                    <code>T-{task.id}</code>
                    <small
                      className={
                        task.priority === "高" ? "CONFLICT push" : "push"
                      }
                    >
                      {task.priority}优先级
                    </small>
                  </div>
                  {readOnly ? (
                    <b>{task.title}</b>
                  ) : (
                    <button onClick={() => setEditing(task)}>
                      {task.title}
                    </button>
                  )}
                  <p>
                    {task.assignee || "未分配"}
                    <br />
                    {task.dueDate || "无截止日期"}
                  </p>
                  {task.code && (
                    <Link
                      href={`${base}/requirements/${task.code}?version=${task.sourceVersion}`}
                    >
                      {task.code} · v{task.sourceVersion}
                    </Link>
                  )}
                  <select
                    aria-label={`T-${task.id} 任务状态`}
                    value={stage}
                    disabled={busy || readOnly}
                    onChange={(event) => {
                      const status = event.target.value;
                      run(() => saveTask({ ...task, status }));
                    }}
                  >
                    {stages.map((name) => (
                      <option key={name}>{name}</option>
                    ))}
                  </select>
                </article>
              ))}
            </section>
          );
        })}
      </div>
    </>
  );
}
