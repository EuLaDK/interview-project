import Link from "next/link";
import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import type { Card } from "@/features/requirements/types";
import { request } from "@/lib/api/client";
import PlanSuggestion, { type Suggestion } from "./PlanSuggestion";
import ScheduleFields from "./ScheduleFields";

export default function TaskPlanner({ close }: { close: () => void }) {
  const { project } = useProject();
  const available = Object.values(project.requirements).filter(
    (c) =>
      c.status === "CONFIRMED" &&
      !project.tasks.some(
        (t) => t.code === c.id && t.sourceVersion === c.version && t.planned,
      ),
  );
  const [code, setCode] = useState(available[0]?.id);
  const card = available.find((c) => c.id === code);
  return (
    <section>
      <div className="row">
        <h1>任务规划</h1>
        <button type="button" className="push" onClick={close}>
          返回看板
        </button>
      </div>
      {available.length ? (
        <label>
          待规划的已确认需求
          <select
            value={card?.id ?? ""}
            onChange={(e) => setCode(e.target.value)}
          >
            <option value="" disabled>
              请选择需求
            </option>
            {available.map((c) => (
              <option key={c.id} value={c.id}>
                {c.id} · v{c.version} · {c.title}
              </option>
            ))}
          </select>
        </label>
      ) : (
        <p>暂无可规划的版本。需求确认后，每个版本可规划一次。</p>
      )}
      {card && (
        <Preview key={card.id + "-" + card.version} card={card} close={close} />
      )}
    </section>
  );
}

function Preview({ card, close }: { card: Card; close: () => void }) {
  const { project, base, busy, run } = useProject();
  const roots = project.tasks.filter(
    (t) => t.code === card.id && t.sourceVersion === card.version,
  );
  const [id, setId] = useState(
    roots.find((t) => t.title === card.title)?.id ?? 0,
  );
  const root = roots.find((t) => t.id === id);
  const criteria = card.acceptanceCriteria.length
    ? card.acceptanceCriteria
    : [card.description];
  const people = project.members;
  const [applied, setApplied] = useState<{
    items: Suggestion;
    revision: number;
  }>();
  function fields(key: string, title: string, owner: string) {
    const suggestion =
      key === "root"
        ? applied?.items.implementation
        : applied?.items.checks[Number(key)];
    const assigned = suggestion?.assignee ?? owner;
    return (
      <div className="row" key={`${key}-${applied?.revision ?? 0}`}>
        <label style={{ flex: 1 }}>
          任务标题
          <input
            name={key + "Title"}
            required
            maxLength={160}
            defaultValue={Array.from(suggestion?.title ?? title)
              .slice(0, 160)
              .join("")}
          />
        </label>
        <label>
          建议负责人
          <select
            name={key + "Owner"}
            defaultValue={people.includes(assigned) ? assigned : ""}
          >
            <option value="">未分配</option>
            {people.map((email) => (
              <option key={email}>{email}</option>
            ))}
          </select>
        </label>
      </div>
    );
  }
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        const item = (key: string) => ({
          title: data.get(key + "Title"),
          assignee: data.get(key + "Owner"),
        });
        const saved = await run(() =>
          request("/task-plans", {
            code: card.id,
            sourceVersion: card.version,
            iteration: data.get("iteration"),
            targetRelease: data.get("targetRelease"),
            rootId: id,
            rootVersion: root?.version,
            implementation: id ? undefined : item("root"),
            checks: criteria.map((_, i) => item(String(i))),
          }),
        );
        if (saved) close();
      }}
    >
      <p>{card.description}</p>
      <Link href={`${base}/requirements/${card.id}?version=${card.version}`}>
        查看来源版本 →
      </Link>
      <h2>实施任务</h2>
      <select
        aria-label="实施任务"
        value={id}
        onChange={(e) => setId(Number(e.target.value))}
      >
        {roots.map((t) => (
          <option key={t.id} value={t.id}>
            复用 T-{t.id} · {t.title} · {t.assignee || "未分配"} · {t.status}
          </option>
        ))}
        <option value={0}>新建实施任务</option>
      </select>
      <PlanSuggestion
        key={`plan-${id}-${root?.version}`}
        card={card}
        root={root}
        apply={(items) =>
          setApplied((previous) => ({
            items,
            revision: (previous?.revision ?? 0) + 1,
          }))
        }
      />
      {!id && fields("root", `实施 · ${card.title}`, project.email)}
      <h3>新增任务排期</h3>
      {root && <small>复用的实施任务保留原排期。</small>}
      <ScheduleFields key={id} task={root} />
      <h2>验证任务 · {criteria.length}</h2>
      <p>
        按{card.acceptanceCriteria.length ? "验收标准" : "需求描述"}
        拆分。请核对任务和负责人，实施完成后才能开始验证，人工验收仍需单独提交。
      </p>
      {criteria.map((criterion, i) => (
        <article key={String(i) + criterion}>
          <small>前置 · {root ? "T-" + root.id : "新建实施任务"}</small>
          <p>{criterion}</p>
          {fields(
            String(i),
            "验证 · " + criterion,
            people[(i + 1) % people.length] ?? "",
          )}
        </article>
      ))}
      <button
        type="submit"
        className="primary"
        disabled={busy || (!!id && !root)}
      >
        确认创建 {criteria.length + (id ? 0 : 1)} 项任务
      </button>
    </form>
  );
}
