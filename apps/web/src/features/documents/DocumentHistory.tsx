import { useState } from "react";
import { request } from "@/lib/api/client";

type Version = { version: number; title: string; body: string };

export default function DocumentHistory({
  id,
  version,
}: {
  id: number;
  version: number;
}) {
  const [items, setItems] = useState<Version[]>();
  const [failed, setFailed] = useState(false);
  return (
    <details
      onToggle={async (event) => {
        if (!event.currentTarget.open) {
          setItems(undefined);
          return;
        }
        setFailed(false);
        try {
          setItems(await request<Version[]>(`/documents/${id}/versions`));
        } catch {
          setItems(undefined);
          setFailed(true);
        }
      }}
    >
      <summary>查看版本历史</summary>
      {failed ? (
        <p role="alert">无法读取历史，请刷新后核对权限。</p>
      ) : !items ? (
        <p>正在读取可见版本…</p>
      ) : (
        items.map((item) => (
          <article key={item.version}>
            <small>
              v{item.version}
              {version === item.version ? " · 当前版本" : ""}
            </small>
            <h3>{item.title}</h3>
            <p style={{ whiteSpace: "pre-wrap" }}>{item.body}</p>
          </article>
        ))
      )}
    </details>
  );
}
