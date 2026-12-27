import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import type { Card } from "@/features/requirements/types";
import { request } from "@/lib/api/client";
import { type GraphData, kinds } from "./relations";

type Relation = GraphData["relations"][number];

function ReviewRow({
  link,
  canReview,
}: {
  link: Relation;
  canReview: boolean;
}) {
  const { run, busy } = useProject();
  const [reason, setReason] = useState("");
  const status = link.historical
    ? link.closedBy
      ? link.confirmed
        ? "已停用"
        : "已驳回"
      : "已过期"
    : link.confirmed
      ? "已生效"
      : "待复核";
  function review(action: "CONFIRM" | "REJECT" | "RETIRE") {
    return run(() =>
      request(`/relations/${link.id}/review`, {
        action,
        reason: action === "CONFIRM" ? "" : reason.trim(),
      }),
    );
  }
  return (
    <article>
      <b>
        {status} · {link.source} v{link.sourceVersion} → {kinds[link.kind]} →{" "}
        {link.target} v{link.targetVersion}
      </b>
      <p>{link.evidence}</p>
      <small>
        提议人 {link.proposer}
        {link.reviewer && ` · 确认人 ${link.reviewer}`}
        {link.closedBy && ` · 操作人 ${link.closedBy}`}
      </small>
      {link.closeReason && <p>关闭原因 · {link.closeReason}</p>}
      {canReview && !link.historical && (
        <div className="filters">
          {!link.confirmed && (
            <button
              type="button"
              disabled={busy}
              onClick={() => review("CONFIRM")}
            >
              确认关系
            </button>
          )}
          <label>
            {link.confirmed ? "停用理由" : "驳回理由"}
            <input
              maxLength={1000}
              value={reason}
              onChange={(event) => setReason(event.target.value)}
            />
          </label>
          <button
            type="button"
            disabled={busy || !reason.trim()}
            onClick={() => review(link.confirmed ? "RETIRE" : "REJECT")}
          >
            {link.confirmed ? "停用关系" : "驳回关系"}
          </button>
        </div>
      )}
    </article>
  );
}

export default function RelationManager({
  card,
  graph,
}: {
  card: Card;
  graph: GraphData;
}) {
  const { project, run, busy } = useProject();
  const [kind, setKind] = useState("DEPENDS");
  const [selected, setSelected] = useState("");
  const [evidence, setEvidence] = useState("");
  const current =
    card.version === graph.currentVersion && card.status === "CONFIRMED";
  const canReview =
    current && (project.role === "Owner" || project.role === "Admin");
  const manual = graph.relations.filter((link) => link.origin === "MANUAL");
  const closed = manual.filter((link) => link.historical);
  const targets = Object.values(project.requirements).filter(
    (other) => other.id !== card.id && other.status === "CONFIRMED",
  );
  // 将版本绑定到选择值。焦点刷新时若目标已更新，需要用户重新核对后再选。
  const target = targets.find(
    (other) => `${other.id}@${other.version}` === selected,
  );
  const canPropose = current && project.role !== "Viewer" && targets.length > 0;
  if (!canPropose && !manual.length) return null;

  async function propose() {
    if (!target) return;
    const result = await run(() =>
      request<{ id: number }>("/relations", {
        source: card.id,
        sourceVersion: card.version,
        target: target.id,
        targetVersion: target.version,
        kind,
        evidence: evidence.trim(),
      }),
    );
    if (result) setEvidence("");
  }
  return (
    <section className="graph-evidence relation-manager">
      <h2>人工关系</h2>
      {canPropose && (
        <details>
          <summary>提议关系</summary>
          <p>
            从 {card.id} v{card.version}{" "}
            指向目标需求。提交的依据对项目成员可见，确认后用于检索和影响分析。
          </p>
          <div className="filters">
            <label>
              关系类型
              <select
                value={kind}
                onChange={(event) => setKind(event.target.value)}
              >
                {Object.entries(kinds).map(([key, label]) => (
                  <option key={key} value={key}>
                    {label}
                  </option>
                ))}
              </select>
            </label>
            <label>
              目标需求
              <select
                value={target ? selected : ""}
                onChange={(event) => setSelected(event.target.value)}
              >
                <option value="">请选择正式版本</option>
                {targets.map((other) => (
                  <option key={other.id} value={`${other.id}@${other.version}`}>
                    {other.id} v{other.version} · {other.title}
                  </option>
                ))}
              </select>
            </label>
          </div>
          {selected && !target && (
            <p role="alert">目标版本已变化，请重新选择。</p>
          )}
          <label>
            提议依据
            <textarea
              disabled={busy}
              maxLength={2000}
              value={evidence}
              onChange={(event) => setEvidence(event.target.value)}
            />
          </label>
          <button
            type="button"
            disabled={busy || !target || !evidence.trim()}
            onClick={propose}
          >
            提交关系
          </button>
        </details>
      )}
      {canReview && (
        <p>
          确认或停用会让项目中待处理的影响报告进入复核。任一端发布新版本时，旧关系自动关闭。
        </p>
      )}
      {manual
        .filter((link) => !link.historical)
        .map((link) => (
          <ReviewRow key={link.id} link={link} canReview={canReview} />
        ))}
      {!!closed.length && (
        <details>
          <summary>已关闭记录（{closed.length}）</summary>
          {closed.map((link) => (
            <ReviewRow key={link.id} link={link} canReview={false} />
          ))}
        </details>
      )}
    </section>
  );
}
