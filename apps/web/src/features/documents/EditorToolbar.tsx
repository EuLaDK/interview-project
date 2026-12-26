import type { Editor } from "@tiptap/react";
import { useProject } from "@/components/layout/ProjectLayout";

export default function EditorToolbar({
  editor,
  command,
}: {
  editor: Editor;
  command: boolean;
}) {
  const { project } = useProject();
  const actions = [
    ["正文段落", () => editor.chain().focus().setParagraph().run()],
    [
      "一级标题",
      () => editor.chain().focus().toggleHeading({ level: 1 }).run(),
    ],
    [
      "二级标题",
      () => editor.chain().focus().toggleHeading({ level: 2 }).run(),
    ],
    ["加粗", () => editor.chain().focus().toggleBold().run()],
    ["斜体", () => editor.chain().focus().toggleItalic().run()],
    ["无序列表", () => editor.chain().focus().toggleBulletList().run()],
    ["有序列表", () => editor.chain().focus().toggleOrderedList().run()],
    ["引用", () => editor.chain().focus().toggleBlockquote().run()],
    ["代码块", () => editor.chain().focus().toggleCodeBlock().run()],
    ["撤销", () => editor.chain().focus().undo().run()],
    ["重做", () => editor.chain().focus().redo().run()],
  ] as const;
  function insert(requirementId: string) {
    if (!requirementId) return;
    const chain = editor.chain().focus();
    const { from } = editor.state.selection;
    if (command) chain.deleteRange({ from: from - 3, to: from });
    chain
      .insertContent({ type: "requirementBlock", attrs: { requirementId } })
      .run();
  }
  return (
    <>
      <div className="filters doc-tools">
        {actions.map(([title, action]) => (
          <button type="button" key={title} onClick={action}>
            {title}
          </button>
        ))}
      </div>
      <label>
        插入需求卡片
        <select value="" onChange={(event) => insert(event.target.value)}>
          <option value="">在光标处插入引用…</option>
          {Object.values(project.requirements).map((card) => (
            <option key={card.id} value={card.id}>
              {card.id} · {card.title}
            </option>
          ))}
        </select>
      </label>
      {command && (
        <div className="doc-commands">
          <b>选择一条需求</b>
          {Object.values(project.requirements).map((card) => (
            <button type="button" key={card.id} onClick={() => insert(card.id)}>
              {card.id} · {card.title}
            </button>
          ))}
        </div>
      )}
    </>
  );
}
