export const evidenceLabels = {
  MERGE: "PR 已合并",
  TEST: "测试记录",
  CODE: "代码依据",
  CI: "CI 状态",
  MANUAL: "人工验证",
  PASS: "验收通过",
  RETURN: "退回整改",
};

export type AcceptanceEvent = {
  checkKey?: string;
  pullUrl: string;
  outcome: "" | "SUCCESS" | "FAILURE" | "UNKNOWN";
  id: number;
  code: string;
  version: number;
  criterion: number;
  kind: keyof typeof evidenceLabels;
  note: string;
  author: string;
  createdAt: string;
  taskId: number;
};

// 后端按新到旧排序。新的证据需要重新核对，历史结论仍保留在每项标准的时间线里。
export function result(events: AcceptanceEvent[]) {
  const latest = events[0];
  if (latest?.kind === "PASS" || latest?.kind === "RETURN")
    return evidenceLabels[latest.kind];
  // 新提交的成功记录不能遮住其他 PR 仍未解决的失败。
  if (
    summarize(events).some((group) =>
      group.entries.some((entry) => entry.outcome === "FAILURE"),
    )
  )
    return "存在失败记录，需人工判断";
  const decision = events.find((entry) =>
    ["MERGE", "PASS", "RETURN"].includes(entry.kind),
  );
  if (decision?.kind === "MERGE") return "PR 已合并 · 待验收";
  const item = events.find((entry) => entry.kind !== "CI");
  if (item?.kind === "TEST") return "测试记录待核对";
  if (item?.kind === "MANUAL") return "人工验证待核对";
  if (item?.kind === "CODE") return evidenceLabels.CODE;
  return "证据不足";
}

export const outcomes = {
  "": "未注明",
  SUCCESS: "成功",
  FAILURE: "失败",
  UNKNOWN: "待确认",
};

// 同一 PR 的测试和 CI 独立展示最近结果。退回后只汇总新一轮证据，历史仍然保留。
export function summarize(events: AcceptanceEvent[]) {
  const groups = new Map<string, Map<string, AcceptanceEvent>>();
  for (const item of events) {
    if (item.kind === "RETURN") break;
    if (item.kind === "PASS" || item.kind === "MERGE") continue;
    const group =
      groups.get(item.pullUrl) ?? new Map<string, AcceptanceEvent>();
    const key = item.checkKey ? `CI:${item.checkKey}` : item.kind;
    if (!group.has(key)) group.set(key, item);
    groups.set(item.pullUrl, group);
  }
  return Array.from(groups, ([url, entries]) => ({
    url,
    entries: [...entries.values()],
  }));
}
