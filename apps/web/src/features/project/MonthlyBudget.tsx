import { useState } from "react";
import { request } from "@/lib/api/client";

export type Budget = {
  holds?: {
    requestId: string;
    provider?: string;
    policyVersion?: number;
    task: string;
    model: string;
    payer: string;
    ceilingMicros: number;
    createdAt: string;
  }[];
  reservedMicros: number;
  version: number;
  limitCents: number;
  warnPercent: number;
  remainingMicros: number;
  state: "UNSET" | "NORMAL" | "WARNING" | "EXHAUSTED";
};

export default function MonthlyBudget({
  month,
  budget,
  refresh,
}: {
  month: string;
  budget: Budget;
  refresh: () => Promise<void>;
}) {
  const [amount, setAmount] = useState(
    budget.version ? (budget.limitCents / 100).toFixed(2) : "",
  );
  const [percent, setPercent] = useState(String(budget.warnPercent || 80));
  const [version, setVersion] = useState(budget.version);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const conflict = version !== budget.version;

  async function save() {
    setBusy(true);
    setMessage("");
    setError("");
    try {
      const saved = await request<{ version: number }>(
        "/model-usage/budget",
        {
          month,
          limitCents: Math.round(Number(amount) * 100),
          warnPercent: Number(percent),
          expectedVersion: version,
        },
        "PUT",
      );
      setVersion(saved.version);
      setMessage(`${month} 预算已保存`);
    } catch (error) {
      setError((error as Error).message);
    } finally {
      // 发生并发修改时只更新服务器快照，保留输入框内容供逐项比较。
      await refresh();
      setBusy(false);
    }
  }

  return (
    <article>
      <b>{month} 项目预算</b>
      {budget.reservedMicros > 0 && (
        <details>
          <summary>
            调用预留 ¥{(budget.reservedMicros / 1000000).toFixed(6)}
            ，剩余额度已扣除此金额。
          </summary>
          <p>
            按发起时间排列，最多显示最早的 25
            笔。未确认扣费结果的请求会保留额度。
          </p>
          {budget.holds?.map((item) => (
            <p key={item.requestId}>
              <code>{item.requestId}</code> · {item.task} · {item.model} ·{" "}
              {item.provider &&
                `${item.provider} · 策略 v${item.policyVersion} · `}
              {item.payer} · ¥{(item.ceilingMicros / 1000000).toFixed(6)}
              <br />
              {new Date(item.createdAt)
                .toISOString()
                .slice(0, 19)
                .replace("T", " ")}{" "}
              UTC
            </p>
          ))}
          <button type="button" disabled={busy} onClick={refresh}>
            刷新预留明细
          </button>
        </details>
      )}
      {budget.state === "UNSET" ? (
        <p>该月未设置预算。</p>
      ) : (
        <p>
          预算 ¥{(budget.limitCents / 100).toFixed(2)} · 剩余 ¥
          {(budget.remainingMicros / 1_000_000).toFixed(2)} · 预警线{" "}
          {budget.warnPercent}%
        </p>
      )}
      {budget.state === "WARNING" && (
        <p role="alert">已达到预警线，请核对当月费用。</p>
      )}
      {budget.state === "EXHAUSTED" && (
        <p role="alert">本月没有可用付费额度。本地模拟可继续使用。</p>
      )}
      <p>仅保存所选月份的预算和提醒比例。保存不会开通付费服务。</p>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <label>
          月预算（元）
          <input
            type="number"
            min="0"
            max="21474836.47"
            step="0.01"
            required
            value={amount}
            onChange={(event) => {
              setAmount(event.target.value);
              setMessage("");
            }}
          />
        </label>
        <label>
          预警比例（%）
          <input
            type="number"
            min="1"
            max="100"
            required
            value={percent}
            onChange={(event) => {
              setPercent(event.target.value);
              setMessage("");
            }}
          />
        </label>
        <button type="submit" disabled={busy || conflict}>
          保存预算
        </button>
      </form>
      {error && <p role="alert">{error}</p>}
      {conflict && !busy && (
        <button
          type="button"
          onClick={() => {
            setError("");
            setVersion(budget.version);
          }}
        >
          已核对最新预算，保留我的输入
        </button>
      )}
      {message && !busy && <p role="status">{message}</p>}
    </article>
  );
}
