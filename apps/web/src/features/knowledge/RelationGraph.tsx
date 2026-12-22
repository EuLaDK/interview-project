"use client";

import Link from "next/link";
import { useProject } from "@/components/layout/ProjectLayout";

export default function RelationGraph() {
  const { base, project } = useProject();
  const cards = Object.values(project.requirements);
  if (!base.endsWith("/P-1"))
    return (
      <>
        <h1>知识图谱</h1>
        <section className="graph">
          {!cards.length && (
            <p>保存需求后，可在这里查看引用它的需求、文档和任务。</p>
          )}
          {cards.map((card) => (
            <article key={card.id}>
              <Link href={`${base}/requirements/${card.id}`}>
                {card.id} · {card.title} · v{card.version}
              </Link>
              {cards
                .filter((other) => other.description.includes(`[${card.id}]`))
                .map((other) => (
                  <Link
                    key={other.id}
                    href={`${base}/requirements/${other.id}`}
                  >
                    被 {other.id} 引用
                  </Link>
                ))}
              {project.documents
                .filter((doc) => doc.body.includes(`[${card.id}]`))
                .map((doc) => (
                  <Link key={doc.id} href={base + "/documents"}>
                    文档 · {doc.title}
                  </Link>
                ))}
              {project.tasks
                .filter((task) => task.code === card.id)
                .map((task) => (
                  <Link key={task.id} href={base + "/tasks#task-" + task.id}>
                    T-{task.id} · {task.status}
                  </Link>
                ))}
            </article>
          ))}
        </section>
      </>
    );
  return (
    <>
      <h1>知识图谱</h1>
      <section className="graph">
        <Link className="primary" href={base + "/requirements/REQ-008"}>
          REQ-008 · 邀请链接有效期 · v{project.requirements["REQ-008"]?.version}
        </Link>
        {["REQ-012", "REQ-015", "REQ-018"].map((id, index) => (
          <article key={id}>
            ↓ {["引用文案", "自动提醒", "手动重发"][index]}
            <Link href={base + "/requirements/" + id}>
              {id} · {project.requirements[id]?.title} · v
              {project.requirements[id]?.version}
            </Link>
            <p>{project.requirements[id]?.description}</p>
            {project.tasks
              .filter((task) => task.code === id)
              .map((task) => (
                <Link key={task.id} href={base + "/tasks#task-" + task.id}>
                  T-{task.id} · {task.status}
                </Link>
              ))}
          </article>
        ))}
      </section>
      <div className="row">
        <Link href={base + "/documents"}>项目文档</Link>
        <Link href={base + "/decisions"}>决策记录</Link>
        <Link
          href={base + "/analyses/" + (project.reports.at(-1)?.id || "new")}
        >
          影响分析
        </Link>
      </div>
    </>
  );
}
