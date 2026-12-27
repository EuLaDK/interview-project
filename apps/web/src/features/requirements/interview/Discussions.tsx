import type { Discussion } from "./api";

export default function Discussions({
  items,
  resume,
}: {
  items: Discussion[];
  resume: (id: number) => void;
}) {
  if (!items.length) return null;
  return (
    <details>
      <summary>我的私人讨论 · {items.length}</summary>
      <p>切换时会把正在填写的内容保留为另一份私人讨论。</p>
      {items.map((item) => (
        <button type="button" key={item.id} onClick={() => resume(item.id)}>
          继续讨论 · {item.goal || "未命名讨论"} ·{" "}
          {new Date(item.savedAt).toLocaleString("zh-CN")}
        </button>
      ))}
    </details>
  );
}
