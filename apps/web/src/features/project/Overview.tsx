"use client";

import {
  FileText,
  GitCompareArrows,
  ListChecks,
  Plus,
  Sparkles,
} from "lucide-react";
import Link from "next/link";
import { useProject } from "@/components/layout/ProjectLayout";

export default function Overview() {
  const { base, project } = useProject();
  const { requirements, tasks, reports } = project;
  const pending = reports.filter((report) =>
    ["QUEUED", "RUNNING", "WAITING", "READY"].includes(report.status),
  );
  const applied = reports.filter((report) => report.status === "APPLIED");
  const focus = pending.at(-1) || reports.at(-1);
  const current = focus
    ? requirements[focus.requirementId]
    : Object.values(requirements)[0];
  const analysis = "/analyses/" + (focus?.id || "new");
  const finished = tasks.filter((task) => task.status === "已完成").length;
  // 跨迭代依赖也会阻塞任务，所以先从全部任务建立完成集合。
  const complete = new Set(
    tasks.filter((t) => t.status === "已完成").map((t) => t.id),
  );
  const iterations = new Map<
    string,
    { total: number; done: number; blocked: number }
  >();
  for (const task of tasks) {
    const count = iterations.get(task.iteration) ?? {
      total: 0,
      done: 0,
      blocked: 0,
    };
    count.total++;
    if (complete.has(task.id)) count.done++;
    else if (task.dependsOn.some((id) => !complete.has(id))) count.blocked++;
    iterations.set(task.iteration, count);
  }
  const progress = tasks.length
    ? Math.round((finished / tasks.length) * 100)
    : 0;
  const events = [...reports].reverse().slice(0, 4);
  const statusLabels = {
    QUEUED: "等待分析",
    RUNNING: "分析中",
    WAITING: "待核实",
    READY: "待审批",
    APPLIED: "已发布",
    STALE: "已失效",
    FAILED: "分析失败",
    REJECTED: "已退回",
  };
  const metrics = [
    ["全部需求", Object.keys(requirements).length, "/requirements"],
    ["未完成任务", tasks.length - finished, "/tasks"],
    ["待处理提案", pending.length, analysis],
    ["已发布决策", applied.length, "/decisions"],
  ] as const;
  return (
    <>
      <div className="row">
        <h1>项目概览</h1>
        {project.role !== "Viewer" && (
          <Link href={base + "/requirements/new"} className="push primary">
            <Plus size={17} />
            新建需求
          </Link>
        )}
      </div>
      <div className="metrics">
        {metrics.map(([title, count, path]) => (
          <Link key={title} href={base + path}>
            {title}
            <strong>{count}</strong>
          </Link>
        ))}
      </div>
      <section className="hero">
        <small>
          TracePlan Web ·{" "}
          {tasks.length
            ? progress === 100
              ? "开发完成"
              : "进行中"
            : "需求规划"}
        </small>
        <h2>{project.name}</h2>
        <div className="row">
          {finished} / {tasks.length} 项任务完成
          <b className="push">{progress}%</b>
        </div>
        <progress
          className="task-progress"
          aria-label="任务完成进度"
          max={100}
          value={progress}
        />
      </section>
      <div className="columns overview">
        <div className="stack">
          {iterations.size > 0 && (
            <section>
              <h2>迭代进度</h2>
              {Array.from(iterations, ([iteration, counts]) => (
                <Link
                  key={iteration}
                  href={`${base}/tasks?iteration=${encodeURIComponent(iteration)}`}
                >
                  <b>{iteration || "未排期"}</b>
                  <small className="push">
                    {counts.done}/{counts.total} 已完成 · {counts.blocked} 阻塞
                  </small>
                </Link>
              ))}
            </section>
          )}
          <section>
            <h2 className="row">
              <ListChecks size={19} />
              项目任务
              <Link href={base + "/tasks"} className="push">
                打开看板 →
              </Link>
            </h2>
            {!tasks.length && (
              <p>暂无任务。可以在看板手动创建，或在批准变更后跟进相关工作。</p>
            )}
            {tasks.slice(-6).map((task) => (
              <Link key={task.id} href={base + "/tasks#task-" + task.id}>
                {task.title}
                <small className="push">{task.status}</small>
              </Link>
            ))}
          </section>
          <section>
            <h2>项目文档</h2>
            <Link href={base + "/documents"}>
              <FileText size={18} />
              产品需求文档 · {Object.keys(requirements).length} 条需求
            </Link>
            <Link href={base + "/graph"}>
              <GitCompareArrows size={18} />
              需求关系图
            </Link>
          </section>
        </div>
        <div className="stack">
          <section>
            <h2 className="row">
              <Sparkles size={18} />
              {current?.title || "从第一条需求开始"}
            </h2>
            <small>
              {current?.id} · {focus ? statusLabels[focus.status] : "待提案"}
            </small>
            <p>{current?.description || "保存草稿，核对引用，再提交审核。"}</p>
            {focus && focus.status !== "APPLIED" && (
              <p>提案　{focus.proposedDescription}</p>
            )}
            {focus?.status === "WAITING" && (
              <p>
                {
                  focus.findings.find(
                    (item) => item.questionId && !item.decision,
                  )?.reason
                }
              </p>
            )}
            <Link className="primary" href={base + analysis}>
              {focus ? "查看分析报告" : "分析变更影响"}
            </Link>
          </section>
          <section>
            <h2>项目动态</h2>
            {events.map((report) => (
              <Link key={report.id} href={base + "/analyses/" + report.id}>
                {report.id} · {statusLabels[report.status]}
              </Link>
            ))}
            {!events.length && (
              <Link href={base + "/requirements"}>查看全部需求</Link>
            )}
          </section>
        </div>
      </div>
    </>
  );
}
