import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import IndexStatus from "./IndexStatus";

export type Hit = {
  code: string;
  title: string;
  version: number;
  quote: string;
  score: number;
  via: string;
  viaVersion?: number;
  relation?: { source: string; target: string; kind: string };
};

export function SearchPath({ hit }: { hit: Hit }) {
  const { base, project } = useProject();
  const { relation, via, viaVersion } = hit;
  if (!relation || !viaVersion) return null;
  const origin = via.startsWith("DOC-")
    ? project.documents.find((item) => item.id === Number(via.slice(4)))
    : project.requirements[via];
  if (origin?.version !== viaVersion)
    return <p>关联资料已变化，请重新检索。</p>;
  const code = relation.target;
  const version = code === via ? viaVersion : hit.version;
  return (
    <Link href={`${base}/graph?code=${code}&version=${version}`}>
      {relation.kind === "DOCUMENT" ? "文档引用" : "关联路径"} ·{" "}
      {relation.source} → {relation.target} · 查看图谱
    </Link>
  );
}

export function sourceLink(base: string, hit: Pick<Hit, "code" | "version">) {
  return hit.code.startsWith("DOC-")
    ? `${base}/documents?id=${hit.code.slice(4)}&version=${hit.version}`
    : `${base}/requirements/${hit.code}?version=${hit.version}`;
}

export default function KnowledgeSearch() {
  const { base, project } = useProject();
  const [hits, setHits] = useState<Hit[]>();
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const turn = useRef(0);
  useEffect(() => {
    function clear() {
      turn.current++;
      setHits(undefined);
      setLoading(false);
      setError("");
    }
    document.addEventListener("visibilitychange", clear);
    return () => document.removeEventListener("visibilitychange", clear);
  }, []);
  return (
    <section>
      <h2>检索已确认需求和可见文档</h2>
      {["Owner", "Admin"].includes(project.role) && <IndexStatus />}
      <form
        className="row"
        onSubmit={async (e) => {
          e.preventDefault();
          const data = new FormData(e.currentTarget);
          const params = {
            q: String(data.get("q")),
            mode: String(data.get("mode")),
          };
          setLoading(true);
          setError("");
          setHits(undefined);
          const current = ++turn.current;
          try {
            const results = await request<Hit[]>("/search", params);
            if (current === turn.current) setHits(results);
          } catch (err) {
            if (current === turn.current) setError((err as Error).message);
          } finally {
            if (current === turn.current) setLoading(false);
          }
        }}
      >
        <input
          name="q"
          aria-label="检索词"
          placeholder="输入问题或需求编号"
          maxLength={300}
          required
          disabled={loading}
          onChange={() => setHits(undefined)}
        />
        <select
          style={{ width: "auto" }}
          name="mode"
          aria-label="检索方式"
          disabled={loading}
          onChange={() => setHits(undefined)}
        >
          <option value="hybrid">混合检索 · 含引用</option>
          <option value="keyword">关键词</option>
          <option value="vector">TF-IDF 向量</option>
        </select>
        <button className="primary" type="submit" disabled={loading}>
          {loading ? "检索中…" : "检索"}
        </button>
      </form>
      {error && <p role="alert">{error}</p>}
      {hits?.length === 0 && <p>没有匹配的可见资料。</p>}
      {hits?.map((hit) => {
        // 页面重新获取项目后，不再展示已变更的旧片段。
        const source = hit.code.startsWith("DOC-")
          ? project.documents.find(
              (doc) => doc.id === Number(hit.code.slice(4)),
            )
          : project.requirements[hit.code];
        if (source?.version !== hit.version)
          return <p key={hit.code}>来源已变更，请重新检索。</p>;
        return (
          <article key={hit.code}>
            <Link href={sourceLink(base, hit)}>
              {hit.code} · v{hit.version} · {hit.title}
            </Link>
            <p>{hit.quote}</p>
            <small>相关度 {hit.score.toFixed(3)}</small>
            <SearchPath hit={hit} />
          </article>
        );
      })}
    </section>
  );
}
