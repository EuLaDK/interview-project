import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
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
    <section id="model-usage" aria-label="模型与用量">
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
          <Calls month={month} />
        </>
      )}
    </>
  );
}

type Call = Omit<Usage["items"][number], "calls"> & {
  provider?: string;
  policyVersion?: number;
  id: number;
  report?: string;
  attempt?: number;
  createdAt: string;
};
function Calls({ month }: { month: string }) {
  const { base } = useProject();
  const [open, setOpen] = useState(false);
  const [failed, setFailed] = useState(false);
  const [task, setTask] = useState("");
  const [outcome, setOutcome] = useState("");
  const [report, setReport] = useState("");
  const [pages, setPages] = useState<number[]>([]);
  const before = pages.at(-1);
  const [data, setData] = useState<{ items: Call[]; nextBefore: number }>();
  const [error, setError] = useState("");
  useEffect(() => {
    if (!open) return;
    let active = true;
    const params = new URLSearchParams({
      month,
      failed: String(failed),
      task,
      outcome,
      report,
    });
    if (before) params.set("before", String(before));
    setError("");
    setData(undefined);
    request<{ items: Call[]; nextBefore: number }>(
      "/model-usage/calls?" + params,
    )
      .then((result) => {
        if (active) setData(result);
      })
      .catch((err) => {
        if (active) setError(err.message);
      });
    return () => {
      active = false;
    };
  }, [open, month, failed, report, before, task, outcome]);
  return (
    <section aria-label="调用明细">
      <button type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? "收起调用明细" : "查看调用明细"}
      </button>
      {open && (
        <>
          <div className="filters">
            <label>
              调用任务
              <select
                value={task}
                onChange={(e) => {
                  setPages([]);
                  setTask(e.target.value);
                }}
              >
                <option value="">全部任务</option>
                {Object.entries(tasks).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
            </label>
            <label>
              调用结果
              <select
                value={outcome}
                onChange={(e) => {
                  setPages([]);
                  setOutcome(e.target.value);
                }}
              >
                <option value="">全部结果</option>
                {Object.entries(outcomes)
                  .filter(([value]) => !failed || value !== "OK")
                  .map(([value, label]) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
              </select>
            </label>
          </div>
          <label className="row">
            <input
              type="checkbox"
              checked={failed}
              onChange={(e) => {
                setPages([]);
                setFailed(e.target.checked);
                if (e.target.checked && outcome === "OK") setOutcome("");
              }}
            />
            只看未成功的调用
          </label>
          {report && (
            <button
              type="button"
              onClick={() => {
                setPages([]);
                setReport("");
              }}
            >
              清除报告筛选 · {report}
            </button>
          )}
          {error ? (
            <p role="alert">{error}</p>
          ) : !data ? (
            <p>正在读取调用记录…</p>
          ) : !data.items.length ? (
            <p>本月没有匹配的调用。</p>
          ) : (
            data.items.map((item) => (
              <article key={item.id}>
                <b>
                  #{item.id} · {tasks[item.task]} · {outcomes[item.outcome]}
                </b>
                <p>
                  {new Date(item.createdAt)
                    .toISOString()
                    .slice(0, 19)
                    .replace("T", " ")}{" "}
                  UTC · {item.durationMs} 毫秒 · {item.model} ·{" "}
                  {item.provider &&
                    `${item.provider} · 策略 v${item.policyVersion} · `}
                  {item.payer === "FREE" ? "免费" : item.payer} · ¥
                  {(item.costMicros / 1000000).toFixed(6)}
                </p>
                {item.report && (
                  <div className="row">
                    <Link href={base + "/analyses/" + item.report}>
                      查看报告 {item.report}
                    </Link>
                    {item.attempt && <small>第 {item.attempt} 次尝试</small>}
                    {!report && (
                      <button
                        type="button"
                        onClick={() => {
                          setPages([]);
                          setReport(item.report ?? "");
                        }}
                      >
                        只看此报告
                      </button>
                    )}
                  </div>
                )}
              </article>
            ))
          )}
          {!!pages.length && (
            <button type="button" onClick={() => setPages(pages.slice(0, -1))}>
              上一页调用
            </button>
          )}
          {!!data?.nextBefore && (
            <button
              type="button"
              onClick={() => setPages([...pages, data.nextBefore])}
            >
              下一页调用
            </button>
          )}
        </>
      )}
    </section>
  );
}
