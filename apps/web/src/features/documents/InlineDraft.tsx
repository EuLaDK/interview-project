import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { saveDraft } from "@/features/requirements/api";
import type { Card } from "@/features/requirements/types";

export default function InlineDraft({ card }: { card: Card }) {
  const { busy, run, project } = useProject();
  const [draft, setDraft] = useState<Card>();
  if (!draft) {
    if (card.status !== "DRAFT" || project.role === "Viewer") return null;
    return (
      <button type="button" onClick={() => setDraft(card)}>
        在文档中编辑草稿
      </button>
    );
  }
  const changed = card.version !== draft.version;
  const writable = card.status === "DRAFT" && project.role !== "Viewer";
  return (
    <fieldset>
      <legend>
        编辑 {draft.id} v{draft.version}
      </legend>
      <p>保存将更新项目中所有引用该需求的卡片。文档正文和历史版本保持不变。</p>
      <label>
        草稿标题
        <input
          maxLength={160}
          value={draft.title}
          onChange={(e) => setDraft({ ...draft, title: e.target.value })}
        />
      </label>
      <label>
        草稿描述
        <textarea
          maxLength={12000}
          value={draft.description}
          onChange={(e) => setDraft({ ...draft, description: e.target.value })}
        />
      </label>
      <label>
        验收标准（每行一条）
        <textarea
          value={draft.acceptanceCriteria.join("\n")}
          onChange={(e) =>
            setDraft({
              ...draft,
              acceptanceCriteria: e.target.value.split("\n"),
            })
          }
        />
      </label>
      {!writable ? (
        <p role="alert">已无法编辑该草稿，可复制上方输入。</p>
      ) : (
        changed && (
          <div role="alert">
            <p>需求已更新至 v{card.version}，请核对上方最新内容。</p>
            <button
              type="button"
              onClick={() => setDraft({ ...draft, version: card.version })}
            >
              保留我的输入，基于 v{card.version} 继续
            </button>
          </div>
        )
      )}
      <div className="row">
        <button
          type="button"
          className="primary"
          disabled={
            busy ||
            changed ||
            !writable ||
            !draft.title.trim() ||
            !draft.description.trim()
          }
          onClick={async () => {
            if (await run(() => saveDraft(draft))) setDraft(undefined);
          }}
        >
          保存需求草稿
        </button>
        <button
          type="button"
          disabled={busy}
          onClick={() => setDraft(undefined)}
        >
          取消编辑草稿
        </button>
      </div>
    </fieldset>
  );
}
