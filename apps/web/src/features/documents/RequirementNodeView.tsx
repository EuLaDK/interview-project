import { type NodeViewProps, NodeViewWrapper } from "@tiptap/react";
import Link from "next/link";
import { createContext, useContext } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import DecisionLinks from "@/features/project/DecisionLinks";
import { deliveryLabel } from "@/features/requirements/types";
import InlineDraft from "./InlineDraft";

// undefined 表示正文实时引用。历史页传入空表时，表示旧快照没有留下可靠版本号。
export const SnapshotContext = createContext<
  Record<string, number> | undefined
>(undefined);

export default function RequirementNodeView({
  node,
  editor,
  deleteNode,
}: NodeViewProps) {
  const { base, project } = useProject();
  const snapshot = useContext(SnapshotContext);
  const id = String(node.attrs.requirementId);
  const current = project.requirements[id];
  const card =
    !snapshot || current?.version === snapshot[id]
      ? current
      : current &&
        project.history.find(
          (item) => item.id === id && item.version === snapshot[id],
        );
  const report = project.reports.findLast(
    (item) =>
      item.requirementId === id ||
      item.findings.some((finding) => finding.sourceId === id),
  );
  const detail = `${base}/requirements/${id}`;
  return (
    <NodeViewWrapper contentEditable={false} className="requirement-node">
      {card ? (
        <article>
          <div className="row">
            <b data-drag-handle>
              {id} · {card.title}
            </b>
            <small className="push">
              v{card.version} ·{" "}
              {snapshot
                ? card.status === "DRAFT"
                  ? "草稿"
                  : "已确认"
                : deliveryLabel(card)}
            </small>
          </div>
          <p>{card.description}</p>
          {card.acceptanceCriteria.map((text, index) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: 同一需求版本内按标准编号关联验收证据。
            <p key={index}>
              验收标准 {index + 1} · {text}
            </p>
          ))}
          <div className="filters">
            <Link href={`${detail}?version=${card.version}`}>查看该版</Link>
            {!snapshot &&
              !editor.isEditable &&
              card.delivery &&
              card.acceptanceCriteria.length > 0 && (
                <Link href={`${base}/acceptance?source=${id}/${card.version}`}>
                  验收进度 {card.passed ?? 0}/{card.acceptanceCriteria.length}
                </Link>
              )}
            {!editor.isEditable && <DecisionLinks card={card} />}
            {!snapshot && !editor.isEditable && (
              <>
                <Link href={detail}>需求历史</Link>
                {card.status === "CONFIRMED" && project.role !== "Viewer" && (
                  <Link href={`${base}/analyses/new?target=${id}`}>
                    提出变更
                  </Link>
                )}
                {report && (
                  <Link href={`${base}/analyses/${report.id}`}>影响分析</Link>
                )}
              </>
            )}
            {editor.isEditable && (
              <button type="button" onClick={() => deleteNode()}>
                移除引用
              </button>
            )}
          </div>
          {!snapshot && !editor.isEditable && (
            <InlineDraft key={id} card={card} />
          )}
        </article>
      ) : (
        <p>
          {snapshot && current ? `${id} · 此旧版未保存引用版本` : "引用不可用"}
        </p>
      )}
    </NodeViewWrapper>
  );
}
