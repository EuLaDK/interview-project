import { useState } from "react";
import type { Card } from "@/features/requirements/types";
import { request } from "@/lib/api/client";
import {
  type AcceptanceEvent,
  evidenceLabels,
  outcomes,
  summarize,
} from "./acceptance";

const hints = {
  EMPTY: "证据不足 · 本轮尚未提交证据",
  CI_ONLY: "证据不足 · 只有流水线结果，请补充业务验证",
  FAILED_CHECK: "需人工判断 · 本轮仍有失败记录，请核查对应 PR 和测试步骤",
  UNCERTAIN: "需人工判断 · 有验证结果未注明或待确认",
  MANUAL_REVIEW: "需人工判断 · 请复核人工验证的步骤和范围",
  TESTED: "测试已验证 · 每组均有成功测试记录，请核对覆盖范围",
  PARTIAL: "证据不足 · 部分分组缺少成功测试，请逐组核对",
  CODE_ONLY: "代码支持 · 缺少成功的业务测试记录",
};

type Summary = {
  lastId: number;
  items: { index: number; signal: keyof typeof hints }[];
};

export default function EvidenceSummary({
  card,
  lastId,
  rows,
  reload,
}: {
  card: Card;
  lastId: number;
  rows: AcceptanceEvent[][];
  reload: () => Promise<void>;
}) {
  const [summary, setSummary] = useState<Summary>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function collect() {
    setBusy(true);
    setSummary(undefined);
    setError("");
    try {
      const data = await request<Summary>(
        `/requirements/${card.id}/acceptance/summary?version=${card.version}`,
      );
      // 其他成员可能刚提交证据，避免把最新汇总和旧时间线放在一起。
      if (data.lastId !== lastId) await reload();
      else setSummary(data);
    } catch (error) {
      setError((error as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="stack">
      <button type="button" disabled={busy} onClick={collect}>
        {busy ? "正在汇总…" : "汇总本轮证据"}
      </button>
      {error && <p role="alert">{error}</p>}
      {summary && (
        <section aria-label="本轮证据汇总">
          <b>本轮证据汇总</b>
          <p>
            本地规则按每组最新记录归类，未读取 GitHub
            文件或实际运行测试。点击结果可核对原始记录。
          </p>
          {summary.items.map(({ index, signal }) => (
            <div key={index}>
              <a href={`#criterion-${index}`}>
                第 {index + 1} 项 · {card.acceptanceCriteria[index]}
              </a>
              <br />
              {hints[signal]}
              {summarize(rows[index] ?? []).map((group) => (
                <details key={group.url}>
                  <summary>
                    {group.url
                      ? group.url
                          .replace("https://github.com/", "")
                          .replace("/pull/", " #")
                      : "未关联 PR"}
                    {group.entries.some((e) => e.outcome === "FAILURE") &&
                      " · 仍有失败"}
                    {!group.entries.some(
                      (e) => e.kind === "TEST" && e.outcome === "SUCCESS",
                    ) && " · 缺少成功测试"}
                  </summary>
                  {group.entries.map((entry) => (
                    <a key={entry.id} href={`#evidence-${entry.id}`}>
                      {entry.checkKey ? entry.note : evidenceLabels[entry.kind]}
                      {entry.kind !== "CODE" && ` · ${outcomes[entry.outcome]}`}{" "}
                      · 查看原记录
                    </a>
                  ))}
                </details>
              ))}
            </div>
          ))}
        </section>
      )}
    </div>
  );
}
