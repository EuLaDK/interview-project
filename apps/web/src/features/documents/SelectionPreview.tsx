import type { Node as DocumentNode } from "@tiptap/pm/model";
import type { Editor } from "@tiptap/react";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { proposeChange } from "@/features/analysis/api";
import { saveDraft } from "@/features/requirements/api";
import type { Card } from "@/features/requirements/types";
import { request } from "@/lib/api/client";

const labels = {
  polish: "润色选区",
  extract: "提取需求",
  propose: "分析选区影响",
};
export type SelectedText = {
  action: keyof typeof labels;
  from: number;
  to: number;
  text: string;
  doc: DocumentNode;
};
type Suggestion = Pick<Card, "title" | "description" | "acceptanceCriteria">;

export default function SelectionPreview({
  editor,
  selection,
  close,
}: {
  editor: Editor;
  selection: SelectedText;
  close: () => void;
}) {
  const { project, base, busy, run } = useProject();
  const dialog = useRef<HTMLDialogElement>(null);
  const { text, action, from, to, doc } = selection;
  const [suggestion, setSuggestion] = useState<Suggestion>();
  const [message, setMessage] = useState("");
  const [shared, setShared] = useState(false);
  const [report, setReport] = useState("");
  const targets = Object.values(project.requirements).filter(
    (card) => card.status === "CONFIRMED",
  );
  const [target, setTarget] = useState<Card | undefined>(targets[0]);
  const changed =
    target && project.requirements[target.id]?.version !== target.version;
  useEffect(() => {
    dialog.current?.showModal();
    let active = true;
    // 只把片段交给模拟服务，未保存的其余正文、读者名单和编辑器状态留在浏览器。
    request<Suggestion>("/documents/selection", { action, text })
      .then((result) => {
        if (active) setSuggestion(result);
      })
      .catch((error) => {
        if (active) setMessage(error.message);
      });
    return () => {
      active = false;
    };
  }, [action, text]);

  async function confirm() {
    if (!suggestion || !doc.eq(editor.state.doc)) {
      setMessage("文档已变化，请重新选择文字。");
      return;
    }
    if (action === "polish") {
      // 用纯文本事务保留撤销功能，避免将建议中的 HTML 当作编辑器节点解析。
      editor.view.dispatch(
        editor.state.tr.insertText(suggestion.description, from, to),
      );
      close();
      editor.commands.focus();
      return;
    }
    if (!shared) return;
    if (action === "extract") {
      const card = await run(() =>
        saveDraft({ ...suggestion, id: "", version: 0, status: "DRAFT" }),
      );
      if (!card) {
        setMessage("创建失败，请核对标题和描述后重试。");
        return;
      }
      // 保留选区原文，将引用插在当前段落之后。草稿独立保存，文档仍需手动保存。
      const position = doc.resolve(to).after(1);
      if (!editor.isDestroyed && doc.eq(editor.state.doc))
        editor
          .chain()
          .focus()
          .insertContentAt(position, {
            type: "requirementBlock",
            attrs: { requirementId: card.id },
          })
          .run();
      close();
    } else if (target && !changed) {
      const result = await run(() =>
        proposeChange(target.id, target.version, suggestion.description),
      );
      if (result) setReport(result.analysisId);
      else setMessage("提交失败，请核对需求版本及提案内容。");
    }
  }

  return (
    <dialog
      ref={dialog}
      aria-label={labels[action]}
      onCancel={(event) => {
        event.preventDefault();
        if (!busy) close();
      }}
    >
      <h2>{labels[action]}</h2>
      <small>本机模拟 · 请核对建议</small>
      <h3>选中原文</h3>
      <p>{text}</p>
      {message && <p role="alert">{message}</p>}
      {report ? (
        <>
          <p>提案已提交，审批通过后才会更新正式需求。</p>
          <Link
            href={`${base}/analyses/${report}`}
            target="_blank"
            rel="noopener noreferrer"
          >
            在新标签页查看分析
          </Link>
        </>
      ) : suggestion ? (
        <>
          {action === "propose" && (
            <>
              <label>
                目标正式需求
                <select
                  value={target?.id || ""}
                  onChange={(event) => {
                    setTarget(project.requirements[event.target.value]);
                    setShared(false);
                  }}
                >
                  {targets.map((card) => (
                    <option key={card.id} value={card.id}>
                      {card.id} v{card.version} · {card.title}
                    </option>
                  ))}
                </select>
              </label>
              {!target ? (
                <p>当前还没有已确认的需求。</p>
              ) : (
                <p>
                  <del>{target.description}</del>
                </p>
              )}
              {changed && <p role="alert">目标已更新，请重新打开预览。</p>}
            </>
          )}
          {action === "extract" && (
            <label>
              草稿标题
              <input
                maxLength={160}
                value={suggestion.title}
                onChange={(event) =>
                  setSuggestion({ ...suggestion, title: event.target.value })
                }
              />
            </label>
          )}
          <label>
            {action === "propose" ? "拟替换的完整需求描述" : "建议内容"}
            <textarea
              maxLength={12000}
              value={suggestion.description}
              onChange={(event) =>
                setSuggestion({
                  ...suggestion,
                  description: event.target.value,
                })
              }
            />
          </label>
          {action === "extract" && (
            <label>
              验收标准（每行一条）
              <textarea
                value={suggestion.acceptanceCriteria.join("\n")}
                onChange={(event) =>
                  setSuggestion({
                    ...suggestion,
                    acceptanceCriteria: event.target.value.split("\n"),
                  })
                }
              />
            </label>
          )}
          {action !== "polish" && (
            <label>
              <input
                type="checkbox"
                checked={shared}
                onChange={(event) => setShared(event.target.checked)}
              />{" "}
              确认以上{action === "extract" ? "草稿" : "提案"}
              对全体项目成员可见，即使原文档仅自己可见。
            </label>
          )}
          {action === "extract" && (
            <p>草稿立即创建。插入的卡片需保存文档后才会保留。</p>
          )}
          <button
            type="button"
            className="primary"
            disabled={
              busy ||
              !suggestion.description.trim() ||
              (action !== "polish" && !shared) ||
              (action === "extract" && !suggestion.title.trim()) ||
              (action === "propose" &&
                (!target ||
                  changed ||
                  suggestion.description === target.description))
            }
            onClick={confirm}
          >
            {action === "polish"
              ? "替换选中文字"
              : action === "extract"
                ? "创建草稿并插入卡片"
                : "确认提交分析"}
          </button>
        </>
      ) : (
        !message && <p role="status">正在生成建议…</p>
      )}
      <button type="button" disabled={busy} onClick={close}>
        关闭预览
      </button>
    </dialog>
  );
}
