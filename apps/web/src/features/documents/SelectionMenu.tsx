import type { EditorState } from "@tiptap/pm/state";
import type { Editor } from "@tiptap/react";
import { BubbleMenu } from "@tiptap/react/menus";
import { useState } from "react";
import SelectionPreview, { type SelectedText } from "./SelectionPreview";

// Ctrl+A 会选到文档边界。只有正文恰好一段时，才安全地把它缩到段落内部。
function textRange({ doc, selection }: EditorState) {
  const { from, to, $from, $to } = selection;
  if (
    from === 0 &&
    to === doc.content.size &&
    doc.childCount === 1 &&
    doc.firstChild?.isTextblock
  ) {
    return { from: 1, to: to - 1, type: doc.firstChild.type.name };
  }
  if (!$from.sameParent($to)) return;
  return { from, to, type: $from.parent.type.name };
}

export default function SelectionMenu({ editor }: { editor: Editor }) {
  const [selection, setSelection] = useState<SelectedText>();
  function preview(action: SelectedText["action"]) {
    const range = textRange(editor.state);
    if (!range) return;
    const { from, to } = range;
    const { doc } = editor.state;
    setSelection({ action, from, to, text: doc.textBetween(from, to), doc });
  }
  return (
    <>
      <BubbleMenu
        editor={editor}
        className="selection-menu"
        shouldShow={({ state }) => {
          const range = textRange(state);
          // 限制为同一文本块内的选区，防止替换文字时意外删除需求卡片或列表结构。
          return (
            !!range &&
            ["paragraph", "heading"].includes(range.type) &&
            !!state.doc.textBetween(range.from, range.to).trim()
          );
        }}
      >
        <button type="button" onClick={() => preview("polish")}>
          润色
        </button>
        <button type="button" onClick={() => preview("extract")}>
          提取需求
        </button>
        <button type="button" onClick={() => preview("propose")}>
          分析选区影响
        </button>
      </BubbleMenu>
      {selection && (
        <SelectionPreview
          editor={editor}
          selection={selection}
          close={() => setSelection(undefined)}
        />
      )}
    </>
  );
}
