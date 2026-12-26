"use client";

import {
  EditorContent,
  type JSONContent,
  useEditor,
  useEditorState,
} from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import { documentContent } from "./content";
import EditorToolbar from "./EditorToolbar";
import { RequirementBlock } from "./RequirementBlock";
import { SnapshotContext } from "./RequirementNodeView";
import SelectionMenu from "./SelectionMenu";
import "./document.css";

type Props = {
  source: { body: string; content?: JSONContent };
  onChange?: (content: JSONContent) => void;
  snapshot?: Record<string, number>;
};

export default function DocumentEditor({ source, onChange, snapshot }: Props) {
  const editable = !!onChange;
  // 编辑期间不会因后台轮询重建实例，409 后光标、卡片和撤销栈都保留在本地。
  const editor = useEditor({
    immediatelyRender: false,
    editable,
    extensions: [
      StarterKit.configure({
        heading: { levels: [1, 2, 3] },
        link: { openOnClick: !editable, autolink: false, linkOnPaste: false },
      }),
      RequirementBlock,
    ],
    content: documentContent(source),
    editorProps: {
      attributes: editable
        ? { role: "textbox", "aria-label": "正文", "aria-multiline": "true" }
        : { role: "document" },
    },
    onUpdate: ({ editor }) => onChange?.(editor.getJSON()),
  });
  const command = useEditorState({
    editor,
    selector: ({ editor }) => {
      if (
        !editor?.isEditable ||
        !editor.state.selection.empty ||
        editor.isActive("codeBlock")
      )
        return false;
      const { $from } = editor.state.selection;
      return $from.parent.textBetween(0, $from.parentOffset).endsWith("/需求");
    },
  });
  if (!editor) return <p>正在加载文档…</p>;
  return (
    <SnapshotContext.Provider value={snapshot}>
      {editable && <EditorToolbar editor={editor} command={!!command} />}
      {editable && <SelectionMenu editor={editor} />}
      <EditorContent className="rich-doc" editor={editor} />
    </SnapshotContext.Provider>
  );
}
