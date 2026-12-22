import Link from "next/link";
import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { type Hit, sourceLink } from "@/features/requirements/KnowledgeSearch";
import { request } from "@/lib/api/client";

type Citation = Pick<Hit, "code" | "version">;
type Entry = {
  id: number;
  question: string;
  author: string;
  createdAt: string;
  sources: Citation[];
};

export function SaveConversation({
  recipients,
  question,
  audience,
  hits,
}: {
  question: string;
  audience: string;
  hits: Hit[];
  recipients: string[];
}) {
  const { project } = useProject();
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState("");
  if (project.role === "Viewer") return null;
  if (saved)
    return (
      <p role="status">
        {audience === "project"
          ? "已发布到项目问答"
          : audience === "selected"
            ? "已分享给指定成员"
            : "已保存到个人记录"}
      </p>
    );
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        const confirmed = new FormData(e.currentTarget).has("confirmed");
        setBusy(true);
        setError("");
        try {
          await request("/conversations", {
            question,
            audience,
            confirmed,
            recipients,
            sources: hits.map(({ code, version }) => ({ code, version })),
          });
          setSaved(true);
        } catch (err) {
          setError((err as Error).message);
        } finally {
          setBusy(false);
        }
      }}
    >
      {(audience === "project" || audience === "selected") && (
        <label>
          <input type="checkbox" required name="confirmed" /> 同意公开问题「
          {question}」、我的邮箱和以上引用给
          {audience === "project" ? "全体项目成员" : recipients.join("、")}
        </label>
      )}
      <button type="submit" disabled={busy}>
        {audience === "project"
          ? "发布到项目问答"
          : audience === "selected"
            ? "分享给指定成员"
            : "保存私人记录"}
      </button>
      {error && <p role="alert">{error}</p>}
    </form>
  );
}

export default function ConversationHistory({
  audience,
}: {
  audience: string;
}) {
  const { base, project } = useProject();
  const [items, setItems] = useState<Entry[]>();
  const [error, setError] = useState("");
  async function load() {
    setItems(undefined);
    setError("");
    try {
      setItems(await request<Entry[]>(`/conversations?audience=${audience}`));
    } catch (err) {
      setError((err as Error).message);
    }
  }
  return (
    <section>
      <button type="button" onClick={load}>
        {audience === "project"
          ? "查看项目问答"
          : audience === "selected"
            ? "查看指定成员问答"
            : "查看私人记录"}
      </button>
      {error && <p role="alert">{error}</p>}
      {items?.length === 0 && <p>暂无可见记录</p>}
      {items?.map((item) => {
        // 回查只用已授权的当前项目原文。旧版本或已撤销的引用不做猜测性替换。
        const refs = item.sources.map((ref) => {
          const doc = project.documents.find((d) => "DOC-" + d.id === ref.code);
          const card = project.requirements[ref.code];
          if ((doc ?? card)?.version !== ref.version) return null;
          return (
            <div key={ref.code}>
              <Link href={sourceLink(base, ref)}>
                {ref.code} · v{ref.version}
              </Link>
              <p>{doc?.body ?? card?.description}</p>
            </div>
          );
        });
        if (refs.includes(null)) return null;
        return (
          <article key={item.id}>
            <b>{item.question}</b>
            <p>
              {item.author} · {new Date(item.createdAt).toLocaleString()}
            </p>
            {refs}
          </article>
        );
      })}
    </section>
  );
}
