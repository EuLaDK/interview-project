import { useEffect, useState } from "react";
import { request } from "@/lib/api/client";

const categories = {
  TASK: "我的任务",
  WAITING: "待我决策",
  READY: "待我审批",
  CI: "CI 失败",
  MERGE: "合并待验收",
};
type Item = {
  workspace: string;
  project: string;
  name: string;
  kind: keyof typeof categories;
  id: string;
  title: string;
  detail: string;
  source: string;
  criterion: number;
};

export default function Inbox() {
  const [items, setItems] = useState<Item[]>();
  const [error, setError] = useState("");
  const [kind, setKind] = useState<Item["kind"]>("TASK");
  useEffect(() => {
    let active = true;
    const refresh = () =>
      request<Item[]>("/inbox")
        .then((data) => {
          if (active) {
            setError("");
            setItems(data);
          }
        })
        .catch((error) => {
          if (active) setError(error.message);
        });
    refresh();
    window.addEventListener("focus", refresh);
    return () => {
      window.removeEventListener("focus", refresh);
      active = false;
    };
  }, []);
  if (error) return <p role="alert">{error}</p>;
  if (!items) return <p>正在查询待办…</p>;
  const selected = items.filter((item) => item.kind === kind);
  return (
    <section>
      <h2>跨项目待办</h2>
      <div className="filters">
        {(Object.keys(categories) as Item["kind"][]).map((key) => (
          <button
            type="button"
            key={key}
            aria-pressed={kind === key}
            onClick={() => setKind(key)}
          >
            {categories[key]}{" "}
            <small>{items.filter((item) => item.kind === key).length}</small>
          </button>
        ))}
      </div>
      {!selected.length && <p>暂无需要处理的事项。</p>}
      {selected.map((item) => {
        const base = `/w/${item.workspace}/p/${item.project}`;
        const path =
          kind === "TASK"
            ? `/tasks#task-${item.id}`
            : kind === "CI" || kind === "MERGE"
              ? `/acceptance?source=${encodeURIComponent(item.source)}#evidence-${item.id}`
              : `/analyses/${item.id}`;
        return (
          <a
            key={base + path + item.id}
            href={base + path}
            className="inbox-item"
          >
            <b>{item.title}</b>
            <span>
              {item.name} · {item.project} · {item.detail}
            </span>
          </a>
        );
      })}
    </section>
  );
}
