import { useCallback, useEffect, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";

type Props = {
  id: number;
  version: number;
  body: string;
  historical?: boolean;
};
type Anchor = { start: number; quote: string };
type Comment = Anchor & {
  id: number;
  author: string;
  message: string;
  createdAt: string;
};

export default function DocumentComments(props: Props) {
  const [open, setOpen] = useState(false);
  return (
    <details
      className="document-comments"
      onToggle={(event) => setOpen(event.currentTarget.open)}
    >
      <summary>文档批注 · v{props.version}</summary>
      {open && <CommentPanel {...props} />}
    </details>
  );
}

function CommentPanel({ id, version, body, historical }: Props) {
  const { project } = useProject();
  const path = `/documents/${id}/comments`;
  const [items, setItems] = useState<Comment[]>();
  const [anchor, setAnchor] = useState<Anchor>();
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    try {
      setItems(await request<Comment[]>(`${path}?version=${version}`));
      setError("");
    } catch (error) {
      setItems(undefined);
      setError((error as Error).message);
    }
  }, [path, version]);
  useEffect(() => {
    void load();
  }, [load]);

  // 浏览器用 UTF-16 记录选区，数据库按字符定位。保留原始换行，避免表情或 CRLF 使后面的批注错位。
  function select(text: HTMLTextAreaElement) {
    const { selectionStart, selectionEnd } = text;
    if (selectionStart === selectionEnd) return;
    const units = body.includes("\r\n") ? body.match(/\r\n|[\s\S]/g) : null;
    const original = (end: number) =>
      units ? units.slice(0, end).join("") : body.slice(0, end);
    const before = original(selectionStart);
    const quote = original(selectionEnd).slice(before.length);
    setAnchor({ start: Array.from(before).length, quote });
  }
  async function submit() {
    if (!anchor) return;
    setBusy(true);
    try {
      await request(path, { version, ...anchor, message: message.trim() });
      setMessage("");
      setAnchor(undefined);
      await load();
    } catch (error) {
      setError((error as Error).message);
    } finally {
      setBusy(false);
    }
  }
  const characters = Array.from(body);
  const valid = anchor?.quote.trim() && Array.from(anchor.quote).length <= 1000;
  return (
    <div className="stack">
      {!historical && project.role !== "Viewer" && (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            void submit();
          }}
        >
          <label>
            选择批注原文
            <textarea
              readOnly
              rows={6}
              value={body}
              onSelect={(event) => select(event.currentTarget)}
            />
          </label>
          <small>
            在上方选取 1 至 1000 字。批注对有权查看此版本的成员可见。
          </small>
          {anchor &&
            (valid ? (
              <blockquote>{anchor.quote}</blockquote>
            ) : (
              <p role="alert">请缩短选区并包含有效文字。</p>
            ))}
          <label>
            批注内容
            <textarea
              required
              maxLength={2000}
              disabled={busy}
              value={message}
              onChange={(event) => setMessage(event.target.value)}
            />
          </label>
          <button type="submit" disabled={busy || !valid || !message.trim()}>
            发表批注
          </button>
        </form>
      )}
      {error && <p role="alert">{error}</p>}
      {items && !items.length && <p>此版本暂无批注。</p>}
      {items?.map((item) => (
        <article key={item.id}>
          <small>
            {item.author} · {new Date(item.createdAt).toLocaleString()}
          </small>
          <blockquote>
            {characters
              .slice(Math.max(0, item.start - 20), item.start)
              .join("")}
            <mark>{item.quote}</mark>
            {characters
              .slice(
                item.start + Array.from(item.quote).length,
                item.start + Array.from(item.quote).length + 20,
              )
              .join("")}
          </blockquote>
          <p>{item.message}</p>
        </article>
      ))}
    </div>
  );
}
