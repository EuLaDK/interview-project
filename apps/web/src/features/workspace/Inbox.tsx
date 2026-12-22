import { useEffect, useState } from "react";
import { request } from "@/lib/api/client";

const categories = { TASK: "我的任务", WAITING: "待我决策", READY: "待我审批" };
type Item = {
  workspace: string;
  project: string;
  name: string;
  kind: keyof typeof categories;
  id: string;
  title: string;
  detail: string;
};

export default function Inbox() {
  const [items, setItems] = useState<Item[]>();
  const [error, setError] = useState("");
  const [kind, setKind] = useState<Item["kind"]>("TASK");
  useEffect(() => {
    let active = true;
    request<Item[]>("/inbox")
      .then((data) => {
        if (active) setItems(data);
      })
      .catch((error) => {
        if (active) setError(error.message);
      });
    return () => {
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
          kind === "TASK" ? `/tasks#task-${item.id}` : `/analyses/${item.id}`;
        return (
          <a key={base + path} href={base + path} className="inbox-item">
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
