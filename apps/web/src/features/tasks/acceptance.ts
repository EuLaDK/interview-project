export const evidenceLabels = {
  TEST: "测试记录",
  CODE: "代码依据",
  CI: "CI 状态",
  MANUAL: "人工验证",
  PASS: "验收通过",
  RETURN: "退回整改",
};

export type AcceptanceEvent = {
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
  for (const item of events) {
    if (item.kind === "CI") continue;
    if (item.kind === "TEST") return "测试记录待核对";
    if (item.kind === "MANUAL") return "人工验证待核对";
    return evidenceLabels[item.kind];
  }
  return "证据不足";
}
