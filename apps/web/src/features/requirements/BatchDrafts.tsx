import { useRouter } from "next/navigation";
import { useRef, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";

export default function BatchDrafts() {
  const { project, base, run, busy } = useProject();
  const router = useRouter();
  const attempt = useRef({ body: "", key: "" });
  const [selected, setSelected] = useState<Record<string, number>>({});
  const [proposals, setProposals] = useState<Record<string, string>>({});
  const cards = Object.values(project.requirements).filter(
    (card) => card.status !== "DEPRECATED",
  );
  const items = Object.entries(selected).map(([code, expectedVersion]) => ({
    code,
    expectedVersion,
    ...(project.requirements[code]?.status === "CONFIRMED"
      ? { proposedDescription: proposals[code]?.trim() ?? "" }
      : {}),
  }));
  const stale = items.some(
    (item) => project.requirements[item.code]?.version !== item.expectedVersion,
  );
  if (cards.length < 2 || project.role === "Viewer") return null;
  return (
    <details>
      <summary>分组送审</summary>
      <p>
        选择 2 至 20
        条需求。草稿采用已保存的正文，正式需求需填写新的提案。同批引用会建立前置依赖，请同时选择被引用的草稿。
      </p>
      {cards.map((card) => (
        <label className="row" key={card.id}>
          <input
            type="checkbox"
            checked={!!selected[card.id]}
            onChange={(e) => {
              const next = { ...selected };
              if (e.target.checked) next[card.id] = card.version;
              else delete next[card.id];
              setSelected(next);
            }}
          />
          {card.id} v{card.version} · {card.title} ·{" "}
          {card.status === "DRAFT" ? "草稿" : "正式"}
        </label>
      ))}
      {items.map((item, i) => (
        <article key={item.code}>
          G-{i + 1} · {item.code} ·{" "}
          {project.requirements[item.code]?.description}
          {item.proposedDescription !== undefined && (
            <label>
              {item.code} 变更提案
              <textarea
                maxLength={12000}
                value={proposals[item.code] ?? ""}
                onChange={(e) =>
                  setProposals({ ...proposals, [item.code]: e.target.value })
                }
              />
            </label>
          )}
        </article>
      ))}
      {stale && <p role="alert">已选草稿发生变化，请重新选择。</p>}
      <button type="button" onClick={() => setSelected({})}>
        清空选择
      </button>
      <button
        type="button"
        className="primary"
        disabled={
          busy ||
          stale ||
          items.length < 2 ||
          items.length > 20 ||
          items.some(
            (item) =>
              item.proposedDescription !== undefined &&
              (!item.proposedDescription ||
                item.proposedDescription ===
                  project.requirements[item.code]?.description),
          )
        }
        onClick={async () => {
          const body = JSON.stringify(items);
          if (attempt.current.body !== body)
            attempt.current = { body, key: crypto.randomUUID() };
          const key = attempt.current.key;
          const page = window.location.pathname;
          const submit = () =>
            request<{ batchId: string }>(
              "/analyses/batch",
              { items },
              "POST",
              key,
            );
          const result = await run(async () => {
            try {
              return await submit();
            } catch (error) {
              if (
                !(error instanceof TypeError) ||
                page !== window.location.pathname
              )
                throw error;
              return submit();
            }
          });
          if (result) router.push(base + "/analyses/" + result.batchId);
        }}
      >
        提交 {items.length} 个执行组
      </button>
    </details>
  );
}
