import { useState } from "react";
import { request } from "@/lib/api/client";

const labels = {
  READY: "已同步",
  BACKOFF: "等待重试",
  QUEUED: "排队中",
  RUNNING: "同步中",
  MISSING: "缺少投递记录",
};
type Item = {
  code: string;
  version: number;
  indexed: number;
  attempts: number;
  state: keyof typeof labels;
  nextAttempt?: string;
};

export default function IndexStatus() {
  const [items, setItems] = useState<Item[]>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function refresh(item?: Item) {
    setBusy(true);
    setError("");
    try {
      // 重试请求只负责排队。收到 202 后重新查询，避免把已受理显示为已同步。
      if (item)
        await request(`/index-status/${item.code}/retry`, {
          version: item.version,
        });
      setItems(await request<Item[]>("/index-status"));
    } catch (e) {
      setError((e as Error).message);
      setItems(undefined);
    } finally {
      setBusy(false);
    }
  }
  const waiting = items?.filter((i) => i.state !== "READY") ?? [];
  return (
    <details
      onToggle={(e) => {
        if (e.currentTarget.open && !busy) refresh();
      }}
    >
      <summary>索引同步进度</summary>
      <button type="button" disabled={busy} onClick={() => refresh()}>
        刷新进度
      </button>
      {error && <p role="alert">{error}</p>}
      {items && (
        <p role="status">
          已同步 {items.length - waiting.length} / {items.length}{" "}
          条正式需求。索引落后时检索会实时读取当前原文。
        </p>
      )}
      {waiting.map((i) => (
        <article key={i.code}>
          <b>
            {i.code} · {labels[i.state]}
          </b>
          <p>
            正式 v{i.version} · {i.indexed ? "索引 v" + i.indexed : "尚未同步"}{" "}
            · 已尝试 {i.attempts} 次
          </p>
          {i.nextAttempt && (
            <p>下次尝试 {new Date(i.nextAttempt).toLocaleString()}</p>
          )}
          {i.state === "BACKOFF" && (
            <button type="button" disabled={busy} onClick={() => refresh(i)}>
              立即重试
            </button>
          )}
        </article>
      ))}
    </details>
  );
}
