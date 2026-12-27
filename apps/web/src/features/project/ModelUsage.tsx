import { useCallback, useEffect, useState } from "react";
import { request } from "@/lib/api/client";
import MonthlyBudget, { type Budget } from "./MonthlyBudget";

const tasks = {
  "interview/guide": "需求访谈",
  planning: "任务规划",
  analyze: "影响分析",
  selection: "文档选区",
  search: "知识检索",
  index: "索引更新",
  "acceptance/summary": "验收汇总",
};

const outcomes = {
  OK: "请求成功",
  TIMEOUT: "等待超时",
  CANCELLED: "已取消",
  UNAVAILABLE: "服务不可用",
  REJECTED: "输入被拒绝",
  INVALID_RESPONSE: "响应无效",
};

type Usage = {
  budget: Budget;
  month: string;
  items: {
    task: keyof typeof tasks;
    outcome: keyof typeof outcomes;
    model: string;
    payer: string;
    calls: number;
    durationMs: number;
    costMicros: number;
  }[];
};

export default function ModelUsage() {
  const [month, setMonth] = useState(() =>
    new Date().toISOString().slice(0, 7),
  );
  return (
    <section aria-label="模型与用量">
      <div className="filters">
        <h2>模型与用量</h2>
        <label>
          统计月份（UTC）
          <input
            type="month"
            value={month}
            onChange={(event) => {
              if (event.target.value) setMonth(event.target.value);
            }}
          />
        </label>
      </div>
      <UsageMonth key={month} month={month} />
    </section>
  );
}

function UsageMonth({ month }: { month: string }) {
  const [data, setData] = useState<Usage>();
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    try {
      setData(
        await request<Usage>(`/model-usage?month=${encodeURIComponent(month)}`),
      );
      setError("");
    } catch (error) {
      setError((error as Error).message);
    }
  }, [month]);
  useEffect(() => {
    void load();
  }, [load]);
  const rows = data?.items ?? [];
  const total = rows.reduce((sum, item) => sum + item.calls, 0);
  const failed = rows.reduce(
    (sum, item) => sum + (item.outcome === "OK" ? 0 : item.calls),
    0,
  );
  const cost = rows.reduce((sum, item) => sum + item.costMicros, 0) / 1_000_000;
  return (
    <>
      <p>
        当前项目使用本地规则模拟，未连接付费模型。只统计实际发往 Python
        的请求，未产生计费 Token。
      </p>
      {data && (
        <MonthlyBudget month={month} budget={data.budget} refresh={load} />
      )}
      {error ? (
        <p role="alert">
          {error}{" "}
          <button type="button" onClick={load}>
            重新读取
          </button>
        </p>
      ) : !data ? (
        <p role="status">正在读取统计…</p>
      ) : !total ? (
        <p>该月暂无调用记录。</p>
      ) : (
        <>
          <b>
            {total} 次调用 · {failed} 次未成功 · 费用 ¥{cost.toFixed(2)}
          </b>
          {rows.map((item) => (
            <article
              key={`${item.task}/${item.model}/${item.payer}/${item.outcome}`}
            >
              <div className="row">
                <b>{tasks[item.task]}</b>
                <small className="push">{outcomes[item.outcome]}</small>
              </div>
              <p>
                {item.calls} 次 · 平均{" "}
                {Math.round(item.durationMs / item.calls)} 毫秒 · {item.model} ·{" "}
                {item.payer === "FREE" ? "免费" : item.payer}
              </p>
            </article>
          ))}
        </>
      )}
    </>
  );
}
