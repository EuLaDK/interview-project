import { type NodeViewProps, NodeViewWrapper } from "@tiptap/react";
import Link from "next/link";
import { createContext, useContext } from "react";
import { useProject } from "@/components/layout/ProjectLayout";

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
              v{card.version} · {card.status === "DRAFT" ? "草稿" : "已确认"}
            </small>
          </div>
          <p>{card.description}</p>
          {Array.from(new Set(card.acceptanceCriteria)).map((text) => (
            <p key={text}>✓ {text}</p>
          ))}
          <div className="filters">
            <Link href={`${detail}?version=${card.version}`}>查看该版</Link>
            {!snapshot && !editor.isEditable && (
              <>
                <Link href={detail}>
                  {card.status === "DRAFT" && project.role !== "Viewer"
                    ? "编辑草稿"
                    : "需求历史"}
                </Link>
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
        </article>
      ) : (
        <p>
          {snapshot && current ? `${id} · 此旧版未保存引用版本` : "引用不可用"}
        </p>
      )}
    </NodeViewWrapper>
  );
}
