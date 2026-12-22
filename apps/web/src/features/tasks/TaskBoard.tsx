"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import type { Task } from "@/types/api";
import TaskEditor, { saveTask, stages } from "./TaskEditor";
import TaskPlanner from "./TaskPlanner";

export default function TaskBoard() {
  const query = useSearchParams();
  const iteration = query.get("iteration");
  return <Board key={query.toString()} initialIteration={iteration} />;
}

function Board({ initialIteration }: { initialIteration: string | null }) {
  const { base, project, run, busy } = useProject();
  const [editing, setEditing] = useState<Task>();
  const [filters, setFilters] = useState({
    assignee: "",
    status: "",
    iteration: initialIteration === null ? "" : initialIteration || "__empty__",
    targetRelease: "",
  });
  const labels = {
    assignee: "负责人",
    status: "任务状态",
    iteration: "迭代",
    targetRelease: "目标版本",
  };
  const keys = Object.keys(labels) as (keyof typeof labels)[];
  const mine = filters.assignee === project.email;
  const clear = () =>
    setFilters({ assignee: "", status: "", iteration: "", targetRelease: "" });
  const [planning, setPlanning] = useState(false);
  const canPlan = ["Owner", "Admin"].includes(project.role);
  const byId = new Map(project.tasks.map((t) => [t.id, t]));
  const readOnly = project.role === "Viewer";
  const tasks = project.tasks.filter((task) =>
    keys.every(
      (key) => !filters[key] || filters[key] === (task[key] || "__empty__"),
    ),
  );
  const blank = {
    iteration: filters.iteration === "__empty__" ? "" : filters.iteration,
    targetRelease:
      filters.targetRelease === "__empty__" ? "" : filters.targetRelease,
    dependsOn: [],
    planned: false,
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
  if (planning && canPlan)
    return <TaskPlanner close={() => setPlanning(false)} />;
  if (editing && !readOnly)
    return <TaskEditor task={editing} close={() => setEditing(undefined)} />;
  return (
    <>
      <div className="row">
        <h1>任务看板</h1>
        {canPlan && (
          <button
            type="button"
            onClick={() => {
              clear();
              setPlanning(true);
            }}
          >
            任务规划
          </button>
        )}
        {!readOnly && (
          <button
            type="button"
            className="primary push"
            onClick={() => setEditing(blank)}
          >
            <Plus size={16} />
            新建任务
          </button>
        )}
      </div>
      <div className="filters">
        <button
          type="button"
          aria-pressed={keys.every((key) => !filters[key])}
          onClick={clear}
        >
          全部任务
        </button>
        <button
          type="button"
          aria-pressed={mine}
          onClick={() => setFilters({ ...filters, assignee: project.email })}
        >
          我的任务
        </button>
      </div>
      <div className="row" style={{ flexWrap: "wrap" }}>
        {keys.map((key) => (
          <label key={key} style={{ flex: "1 1 120px" }}>
            {labels[key]}
            <select
              value={filters[key]}
              onChange={(event) =>
                setFilters({ ...filters, [key]: event.target.value })
              }
            >
              <option value="">全部</option>
              {key !== "status" && <option value="__empty__">未设置</option>}
              {Array.from(
                new Set([...project.tasks.map((t) => t[key]), filters[key]]),
              )
                .filter((value) => value && value !== "__empty__")
                .sort()
                .map((value) => (
                  <option key={value}>{value}</option>
                ))}
            </select>
          </label>
        ))}
      </div>
      <p>
        共 {tasks.length} 项 · 已完成{" "}
        {tasks.filter((t) => t.status === "已完成").length} 项
      </p>
      <div className="board">
        {stages
          .filter((stage) => !filters.status || filters.status === stage)
          .map((stage) => {
            const lane = tasks.filter((task) => task.status === stage);
            return (
              <section key={stage}>
                <h2>
                  {stage}
                  <small>{lane.length}</small>
                </h2>
                {!lane.length && <p>暂无任务</p>}
                {lane.map((task) => {
                  const blocked = task.dependsOn
                    .map((id) => byId.get(id))
                    .filter((t) => t && t.status !== "已完成");
                  return (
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
                        <button type="button" onClick={() => setEditing(task)}>
                          {task.title}
                        </button>
                      )}
                      <p>
                        {task.assignee || "未分配"}
                        <br />
                        {task.dueDate || "无截止日期"}
                      </p>
                      {(task.iteration || task.targetRelease) && (
                        <p>
                          {[task.iteration, task.targetRelease]
                            .filter(Boolean)
                            .join(" · ")}
                        </p>
                      )}
                      {task.code && (
                        <Link
                          href={`${base}/requirements/${task.code}?version=${task.sourceVersion}`}
                        >
                          {task.code} · v{task.sourceVersion}
                        </Link>
                      )}
                      {blocked.length > 0 && (
                        <p className="UNCERTAIN">
                          等待前置任务完成 ·{" "}
                          {blocked
                            .map((t) => `T-${t?.id} ${t?.title}`)
                            .join("、")}
                        </p>
                      )}
                      <select
                        aria-label={`T-${task.id} 任务状态`}
                        value={stage}
                        disabled={busy || readOnly || blocked.length > 0}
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
                  );
                })}
              </section>
            );
          })}
      </div>
    </>
  );
}
