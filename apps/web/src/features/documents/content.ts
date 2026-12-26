import type { JSONContent } from "@tiptap/react";

// 在内存中转换旧文档，保留每个换行和重复引用。只有用户主动保存才升级数据库中的正文。
export function documentContent(source: {
  body: string;
  content?: JSONContent;
}): JSONContent {
  if (source.content) return source.content;
  const content: JSONContent[] = [];
  for (const line of source.body.split(/\r?\n/)) {
    if (!line) content.push({ type: "paragraph" });
    line.split(/\[(REQ-\d+)\]/g).forEach((part, index) => {
      if (!part) return;
      content.push(
        index % 2
          ? { type: "requirementBlock", attrs: { requirementId: part } }
          : { type: "paragraph", content: [{ type: "text", text: part }] },
      );
    });
  }
  return { type: "doc", content };
}
