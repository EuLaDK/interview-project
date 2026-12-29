import type { Card } from "@/features/requirements/types";
import type { Project, ProjectDocument, Report } from "@/types/api";

export const kinds = {
  CONTAINS: "包含",
  DEPENDS: "依赖",
  IMPLEMENTS: "实现",
  SOURCE: "来源",
  CONFLICT: "冲突",
  REPLACES: "替代",
};

export type GraphData = {
  currentVersion: number;
  documents: Pick<ProjectDocument, "id" | "title" | "version">[];
  decision: string;
  relations: {
    id: number;
    proposer?: string;
    reviewer?: string;
    closedBy?: string;
    closeReason?: string;
    source: string;
    sourceVersion: number;
    target: string;
    targetVersion: number;
    kind: keyof typeof kinds;
    origin: "REFERENCE" | "EXAMPLE" | "REVIEW" | "MANUAL";
    confirmed: boolean;
    historical: boolean;
    evidence: string;
  }[];
};

export type Neighbor = {
  id: string;
  incoming: boolean;
  title: string;
  label: string;
  status: "有效" | "历史" | "待复核" | "新增" | "保留" | "可能失效";
  evidence: string;
  path: string;
  focus?: string;
};

// 以需求版本为中心。历史任务只说明来源，任务的当前状态不能当作当时的状态。
export function neighbors(
  card: Card,
  graph: GraphData,
  project: Project,
  preview?: Report,
) {
  const result: Neighbor[] = [];
  const history = card.version !== graph.currentVersion;
  const formal = history ? "历史" : "有效";
  // 与 Go 的 Refresh 保持一致，整组发布后按引用方的新正文重建依赖。
  const changes = new Map(
    preview?.groups.flatMap((group) =>
      group.changes.map((change) => [change.resourceId, change] as const),
    ),
  );
  const projected = (source: string) =>
    changes.get(source)?.after ??
    (source === card.id ? preview?.proposedDescription : undefined) ??
    project.requirements[source]?.description;
  const existing = new Set<string>();
  for (const relation of graph.relations) {
    // 驳回记录仅供审计，曾经生效的旧边只在历史图中展示。
    if (relation.historical && (!history || !relation.confirmed)) continue;
    const incoming = relation.target === card.id;
    const code = incoming ? relation.source : relation.target;
    const version = incoming ? relation.sourceVersion : relation.targetVersion;
    const current = project.requirements[code];
    const other =
      current?.version === version
        ? current
        : project.history.find(
            (item) => item.id === code && item.version === version,
          );
    if (!other) continue;
    const explicit = relation.origin === "REFERENCE";
    if (explicit) existing.add(`${relation.source}>${relation.target}`);
    const review = relation.origin === "REVIEW";
    result.push({
      id: `relation-${relation.id}`,
      incoming,
      title: `${code} v${version} · ${other.title}`,
      label: kinds[relation.kind],
      status: relation.historical
        ? "历史"
        : !relation.confirmed
          ? "待复核"
          : !preview
            ? formal
            : !preview.retireReason &&
                explicit &&
                projected(relation.source)?.includes(`[${relation.target}]`)
              ? "保留"
              : "可能失效",
      evidence: review
        ? `由 ${relation.evidence} 同组批准发布。\n${other.description}`
        : relation.evidence,
      path: review
        ? `/analyses/${relation.evidence}`
        : `/requirements/${code}?version=${version}`,
      focus: `/graph?code=${code}&version=${version}`,
    });
  }
  if (preview && !preview.retireReason) {
    // 预览只比较明确的编号引用，分析发现的风险不会直接写成有效关系。
    for (const other of Object.values(project.requirements)) {
      if (other.id === card.id || other.status !== "CONFIRMED") continue;
      const change = changes.get(other.id);
      const title = `${other.id} v${other.version} · ${other.title}`;
      const path = `/analyses/${preview.id}`;
      for (const incoming of change ? [false, true] : [false]) {
        const source = incoming ? other.id : card.id;
        const target = incoming ? card.id : other.id;
        const evidence = projected(source);
        if (
          existing.has(`${source}>${target}`) ||
          !evidence?.includes(`[${target}]`)
        )
          continue;
        result.push({
          id: `new-${source}-${target}`,
          incoming,
          title,
          label: "依赖",
          status: "新增",
          evidence,
          path,
        });
      }
      if (change) {
        result.push({
          id: `review-${other.id}`,
          incoming: true,
          title,
          label: "来源",
          status: "新增",
          evidence: `若同组批准，将记录 ${preview.id} 为发布依据。\n${change.after}`,
          path,
        });
      }
    }
    for (const finding of preview.findings) {
      if (finding.kind === "REFERENCE") continue;
      result.push({
        id: `risk-${finding.sourceId}`,
        incoming: false,
        title: `${finding.sourceId} v${finding.sourceVersion}`,
        label: finding.kind === "CONFLICT" ? "冲突" : "核实",
        status: "待复核",
        evidence: [finding.quote, finding.reason, finding.decision]
          .filter(Boolean)
          .join("\n"),
        path: `/analyses/${preview.id}`,
      });
    }
  }
  for (const doc of graph.documents) {
    result.push({
      id: `doc-${doc.id}-${doc.version}`,
      incoming: true,
      title: `${doc.title} · v${doc.version}`,
      label: "文档引用",
      status: preview?.retireReason ? "可能失效" : formal,
      evidence: preview?.retireReason
        ? `文档仍引用 [${card.id}]，废弃后请核对原文。`
        : history
          ? `保存此快照时引用了 ${card.id} v${card.version}。`
          : `文档中的 [${card.id}] 跟随需求最新版本。`,
      path: `/documents?id=${doc.id}${history ? `&version=${doc.version}&snapshot=1` : ""}`,
    });
  }
  for (const task of project.tasks) {
    if (task.code !== card.id || task.sourceVersion !== card.version) continue;
    result.push({
      id: `task-${task.id}`,
      incoming: true,
      title: `T-${task.id} · ${task.title}`,
      label: "实现",
      status: formal,
      evidence: `任务来源为 ${card.id} v${card.version}，目前${task.status}。`,
      path: `/tasks#task-${task.id}`,
    });
  }
  if (graph.decision)
    result.push({
      id: "decision",
      incoming: false,
      title: "公开访谈决策",
      label: "来源",
      status: formal,
      evidence: graph.decision,
      path: `/decisions#interview-${card.id}`,
    });
  for (const report of project.reports) {
    const published =
      report.status === "APPLIED" &&
      report.groups.some((group) =>
        group.changes.some(
          (change) =>
            change.resourceId === card.id &&
            change.baseVersion + 1 === card.version,
        ),
      );
    const used =
      report.requirementId === card.id && report.baseVersion === card.version;
    if (!published && !used) continue;
    const pending = ["WAITING", "READY"].includes(report.status);
    const details = report.findings
      .filter((item) => item.decision)
      .map((item) => `${item.sourceId} · ${item.decision}`);
    result.push({
      id: report.id,
      incoming: !published,
      title: `${report.id} · ${published ? (report.retireReason ? "废弃记录" : "发布记录") : "分析记录"}`,
      label: published ? "来源" : "分析依据",
      status: published ? formal : pending ? "待复核" : "历史",
      evidence: [report.retireReason, report.proposedDescription, ...details]
        .filter(Boolean)
        .join("\n"),
      path: `/analyses/${report.id}`,
    });
  }
  return result;
}
