export const evidenceLabels = {
  TEST: "测试记录",
  CODE: "代码依据",
  CI: "CI 状态",
  MANUAL: "人工验证",
  PASS: "验收通过",
  RETURN: "退回整改",
};

export type AcceptanceEvent = {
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
  const ci = new Set<string>();
  for (const item of events) {
    // 同一个 PR 只看最近一次 CI。恢复成功后应继续检查业务证据。
    if (item.kind === "CI") {
      if (ci.has(item.pullUrl)) continue;
      ci.add(item.pullUrl);
      if (item.outcome === "FAILURE") return "存在失败记录，需人工判断";
      continue;
    }
    if (item.outcome === "FAILURE") return "存在失败记录，需人工判断";
    if (item.kind === "TEST") return "测试记录待核对";
    if (item.kind === "MANUAL") return "人工验证待核对";
    return evidenceLabels[item.kind];
  }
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
    if (item.kind === "PASS") continue;
    const group =
      groups.get(item.pullUrl) ?? new Map<string, AcceptanceEvent>();
    if (!group.has(item.kind)) group.set(item.kind, item);
    groups.set(item.pullUrl, group);
  }
  return Array.from(groups, ([url, entries]) => ({
    url,
    entries: [...entries.values()],
  }));
}
