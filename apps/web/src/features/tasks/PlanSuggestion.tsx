import { useState } from "react";
import type { Card } from "@/features/requirements/types";
import { request } from "@/lib/api/client";
import type { Task } from "@/types/api";

type SuggestedTask = { title: string; assignee: string; open: number };
export type Suggestion = {
  implementation: SuggestedTask | null;
  checks: SuggestedTask[];
};

export default function PlanSuggestion({
  card,
  root,
  apply,
}: {
  card: Card;
  root: Task | undefined;
  apply: (items: Suggestion) => void;
}) {
  const [suggestion, setSuggestion] = useState<Suggestion>();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  async function generate() {
    setLoading(true);
    setError("");
    setSuggestion(undefined);
    try {
      setSuggestion(
        await request<Suggestion>("/task-plans/preview", {
          code: card.id,
          sourceVersion: card.version,
          rootId: root?.id ?? 0,
          rootVersion: root?.version,
        }),
      );
    } catch (error) {
      setError((error as Error).message);
    } finally {
      setLoading(false);
    }
  }
  return (
    <>
      <button type="button" onClick={generate} disabled={loading}>
        {loading ? "正在拆分任务…" : "生成规划建议"}
      </button>
      {error && <p role="alert">{error}</p>}
      {suggestion && (
        <article aria-label="规划建议">
          <h3>本机模拟 · 待核对</h3>
          <p>
            按本项目未完成任务数从少到多分配，计入本轮已建议的任务。所有验证任务均需等待实施完成。
          </p>
          {root && (
            <p>
              复用 T-{root.id} · {root.title}，保留原负责人和排期。
            </p>
          )}
          {[
            ...(suggestion.implementation ? [suggestion.implementation] : []),
            ...suggestion.checks,
          ].map((task) => (
            <p key={`${task.assignee}-${task.open}`}>
              <b>{task.title}</b>
              <br />
              {task.assignee || "未分配"} · 分配前有 {task.open} 项待办
            </p>
          ))}
          <p>采用后会替换以下新增任务的标题和负责人，排期保持不变。</p>
          <div className="filters">
            <button
              type="button"
              className="primary"
              onClick={() => {
                apply(suggestion);
                setSuggestion(undefined);
              }}
            >
              采用建议
            </button>
            <button type="button" onClick={() => setSuggestion(undefined)}>
              保留当前填写
            </button>
          </div>
        </article>
      )}
    </>
  );
}
