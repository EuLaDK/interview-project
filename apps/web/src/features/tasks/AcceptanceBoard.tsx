"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import { type AcceptanceEvent, result } from "./acceptance";
import CriterionReview from "./CriterionReview";
import EvidenceSummary from "./EvidenceSummary";

export default function AcceptanceBoard() {
  const { base, project } = useProject();
  const [events, setEvents] = useState<AcceptanceEvent[]>();
  const query = useSearchParams();
  const [selected, setSelected] = useState(query.get("source") ?? "");
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    try {
      setEvents(await request<AcceptanceEvent[]>("/acceptance"));
      setError("");
    } catch (error) {
      setEvents(undefined);
      setError((error as Error).message);
    }
  }, []);
  useEffect(() => {
    load();
  }, [load]);
  const cards = [
    ...Object.values(project.requirements),
    ...project.history,
  ].filter((item) => item.status === "CONFIRMED");
  const card =
    cards.find((item) => `${item.id}/${item.version}` === selected) || cards[0];
  if (!card)
    return (
      <section>
        <h1>交付验收</h1>
        <p>发布需求后，可在这里逐项提交证据和验收意见。</p>
      </section>
    );
  const historical = project.requirements[card.id]?.version !== card.version;
  const lastId =
    events?.find(
      (event) => event.code === card.id && event.version === card.version,
    )?.id ?? 0;
  const tasks = project.tasks.filter(
    (task) => task.code === card.id && task.sourceVersion === card.version,
  );
  const rows = card.acceptanceCriteria.map(
    (_, index) =>
      events?.filter(
        (item) =>
          item.code === card.id &&
          item.version === card.version &&
          item.criterion === index,
      ) || [],
  );
  return (
    <>
      <h1>交付验收</h1>
      <div className="columns">
        <section>
          <label>
            需求版本
            <select
              value={`${card.id}/${card.version}`}
              onChange={(event) => setSelected(event.target.value)}
            >
              {cards.map((item) => (
                <option
                  key={`${item.id}/${item.version}`}
                  value={`${item.id}/${item.version}`}
                >
                  {item.id} · v{item.version} · {item.title}
                </option>
              ))}
            </select>
          </label>
          <p>{card.description}</p>
          <Link
            href={`${base}/requirements/${card.id}?version=${card.version}`}
          >
            查看该版原文
          </Link>
          <h2>关联任务</h2>
          {!tasks.length && <p>该版暂无关联任务。</p>}
          {tasks.map((task) => (
            <Link key={task.id} href={`${base}/tasks#task-${task.id}`}>
              T-{task.id} · {task.title} · {task.status}
            </Link>
          ))}
        </section>
        <section className="stack">
          <h2>
            {historical ? "历史验收记录" : "逐项核对"}
            {events &&
              rows.length > 0 &&
              ` · ${rows.filter((items) => result(items) === "验收通过").length}/${rows.length} 项通过`}
          </h2>
          <p>代码、测试和 CI 记录由成员手动填写。项目负责人核对后给出结论。</p>
          {!historical && events && rows.length > 0 && (
            <EvidenceSummary
              key={`${card.id}/${card.version}/${lastId}`}
              card={card}
              lastId={lastId}
              reload={load}
            />
          )}
          {!rows.length && <p>该版本未定义验收标准。</p>}
          {error && <p role="alert">{error}</p>}
          {events &&
            rows.map((items, index) => (
              <CriterionReview
                // biome-ignore lint/suspicious/noArrayIndexKey: 标准编号是不可变版本内的业务主键。
                key={`${card.id}/${card.version}/${index}`}
                card={card}
                index={index}
                events={items}
                historical={historical}
                reload={load}
              />
            ))}
        </section>
      </div>
    </>
  );
}
