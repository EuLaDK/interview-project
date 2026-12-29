import { useEffect, useState } from "react";
import { request } from "@/lib/api/client";

const categories = {
  TASK: "我的任务",
  WAITING: "待我决策",
  READY: "待我审批",
  DEPENDENCY: "等待前置组",
  PAUSED: "分析待恢复",
  BUDGET: "预算预警",
  CI: "CI 失败",
  MERGE: "合并待验收",
};
type Item = {
  read: boolean;
  revision: string;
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
  const [unreadOnly, setUnreadOnly] = useState(false);
  const [notice, setNotice] = useState("");
  const [refreshId, reload] = useState(0);
  useEffect(() => {
    let active = true;
    let serial = refreshId;
    const refresh = () => {
      if (document.hidden) return;
      const current = ++serial;
      request<Item[]>("/inbox")
        .then((data) => {
          if (active && current === serial) {
            setError("");
            setItems(data);
          }
        })
        .catch((error) => {
          if (active && current === serial) setError(error.message);
        });
    };
    refresh();
    const timer = window.setInterval(refresh, 30000);
    document.addEventListener("visibilitychange", refresh);
    window.addEventListener("focus", refresh);
    return () => {
      window.removeEventListener("focus", refresh);
      active = false;
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [refreshId]);
  if (error) return <p role="alert">{error}</p>;
  if (!items) return <p>正在查询待办…</p>;
  const visible = items.filter((item) => !unreadOnly || !item.read);
  const selected = visible.filter((item) => item.kind === kind);
  return (
    <section>
      <h2>跨项目待办</h2>
      <label>
        <input
          type="checkbox"
          checked={unreadOnly}
          onChange={(e) => setUnreadOnly(e.target.checked)}
        />
        只看未读（{items.filter((item) => !item.read).length}）
      </label>
      {notice && <p role="alert">{notice}</p>}
      <div className="filters">
        {(Object.keys(categories) as Item["kind"][]).map((key) => (
          <button
            type="button"
            key={key}
            aria-pressed={kind === key}
            onClick={() => setKind(key)}
          >
            {categories[key]}{" "}
            <small>{visible.filter((item) => item.kind === key).length}</small>
          </button>
        ))}
      </div>
      {!selected.length && <p>暂无需要处理的事项。</p>}
      {selected.map((item) => {
        const base = `/w/${item.workspace}/p/${item.project}`;
        const path =
          kind === "BUDGET"
            ? "/settings#model-usage"
            : kind === "TASK"
              ? `/tasks#task-${item.id}`
              : kind === "CI" || kind === "MERGE"
                ? `/acceptance?source=${encodeURIComponent(item.source)}#evidence-${item.id}`
                : `/analyses/${item.id}`;
        return (
          <div key={base + path + item.id} className="row">
            <a href={base + path} className="inbox-item">
              <b>{item.title}</b>
              <span>
                {item.name} · {item.project} · {item.detail}
              </span>
            </a>
            {item.read ? (
              <small>已读</small>
            ) : (
              <button
                type="button"
                onClick={async () => {
                  setNotice("");
                  const { project, kind, id, revision } = item;
                  try {
                    await request(
                      "/inbox",
                      { project, kind, id, revision },
                      "PUT",
                    );
                  } catch (err) {
                    setNotice((err as Error).message);
                  } finally {
                    reload((n) => n + 1);
                  }
                }}
              >
                标为已读
              </button>
            )}
          </div>
        );
      })}
    </section>
  );
}
