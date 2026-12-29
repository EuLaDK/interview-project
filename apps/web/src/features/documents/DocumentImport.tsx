import type { JSONContent } from "@tiptap/react";
import { useState } from "react";
import type { ProjectDocument } from "@/types/api";

type Section = { line: number; text: string; selected: boolean };

// 导入只构造文本与标题节点，不解释 HTML、图片、脚本和外部链接。
function block(line: string, markdown: boolean): JSONContent {
  const heading = markdown && /^(#{1,3})\s+(.+)$/.exec(line);
  if (heading && heading[1] && heading[2])
    return {
      type: "heading",
      attrs: { level: heading[1].length },
      content: [{ type: "text", text: heading[2] }],
    };
  return line
    ? { type: "paragraph", content: [{ type: "text", text: line }] }
    : { type: "paragraph" };
}

export default function DocumentImport({
  onImport,
  expanded,
}: {
  expanded: boolean;
  onImport: (doc: ProjectDocument) => void;
}) {
  const [parts, setParts] = useState<Section[]>([]);
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const selected = parts.filter((part) => part.selected);
  const text = selected.map((part) => part.text).join("\n\n");
  const markdown = /\.(md|markdown)$/i.test(name);
  async function read(file: File) {
    setError("");
    setParts([]);
    if (!/\.(txt|md|markdown)$/i.test(file.name) || file.size > 200003) {
      setError("请选择不超过 5 万字的 UTF-8 文本或 Markdown 文件。");
      return;
    }
    setLoading(true);
    try {
      const source = new TextDecoder("utf-8", { fatal: true })
        .decode(await file.arrayBuffer())
        .replace(/\r\n?/g, "\n");
      if (
        !source.trim() ||
        source.includes("\0") ||
        Array.from(source).length > 50000
      ) {
        setError("正文为空、含有二进制内容或超过 5 万字。");
        return;
      }
      const sections: Section[] = [];
      let current: Section | undefined;
      for (const [index, line] of source.split("\n").entries()) {
        if (!line.trim()) {
          current = undefined;
          continue;
        }
        if (
          !current ||
          (/\.(md|markdown)$/i.test(file.name) && /^#{1,3}\s/.test(line))
        ) {
          current = { line: index + 1, text: line, selected: true };
          sections.push(current);
        } else current.text += "\n" + line;
      }
      setName(file.name);
      setParts(sections);
    } catch {
      setError("无法读取，请将文件保存为 UTF-8 后重试。");
    } finally {
      setLoading(false);
    }
  }
  return (
    <details open={expanded}>
      <summary>导入文档</summary>
      <p>
        本地预览 UTF-8 文本或 Markdown，最多 5
        万字。按空行和一至三级标题拆分，其他标记保留原文。保存前可继续编辑。
      </p>
      <label>
        选择本地文件
        <input
          type="file"
          accept=".txt,.md,.markdown"
          disabled={loading}
          onChange={(event) => {
            const file = event.target.files?.[0];
            event.target.value = "";
            if (file) void read(file);
          }}
        />
      </label>
      {error && <p role="alert">{error}</p>}
      {parts.length > 0 && (
        <>
          <p>
            {name} · 已选 {selected.length}/{parts.length} 段
          </p>
          <div className="row">
            <button
              type="button"
              onClick={() =>
                setParts(parts.map((p) => ({ ...p, selected: true })))
              }
            >
              全选段落
            </button>
            <button
              type="button"
              onClick={() =>
                setParts(parts.map((p) => ({ ...p, selected: false })))
              }
            >
              清空选择
            </button>
          </div>
          <div className="import-preview">
            {parts.map((part) => (
              <label key={part.line}>
                <input
                  type="checkbox"
                  checked={part.selected}
                  onChange={() =>
                    setParts(
                      parts.map((p) =>
                        p === part ? { ...p, selected: !p.selected } : p,
                      ),
                    )
                  }
                />
                <small>第 {part.line} 行</small>
                <span>{part.text}</span>
              </label>
            ))}
          </div>
          {Array.from(text).length > 50000 && (
            <p role="alert">段落间隔计入长度，请减少选中内容。</p>
          )}
          <button
            type="button"
            className="primary"
            disabled={!text || Array.from(text).length > 50000}
            onClick={() =>
              onImport({
                id: 0,
                version: 0,
                title: name.replace(/\.[^.]+$/, "").slice(0, 160),
                body: "",
                content: {
                  type: "doc",
                  content: text
                    .split("\n")
                    .map((line) => block(line, markdown)),
                },
                visibility: "PRIVATE",
                manage: true,
                readers: [],
              })
            }
          >
            将所选段落放入编辑器
          </button>
          <button type="button" onClick={() => setParts([])}>
            取消导入
          </button>
        </>
      )}
    </details>
  );
}
