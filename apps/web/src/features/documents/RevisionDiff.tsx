import Link from "next/link";
import { useMemo, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import type { ProjectDocument } from "@/types/api";
import { textChanges } from "./textChanges";

export type Revision = Pick<
  ProjectDocument,
  "version" | "title" | "body" | "content"
> & { referenceVersions: Record<string, number> };

function ChangedText({ before, after }: { before: string; after: string }) {
  const { spans, simplified } = useMemo(
    () => textChanges(before, after),
    [before, after],
  );
  return (
    <>
      {simplified && <small>改动较多，已合并显示变化区域。</small>}
      <p className="revision-change">
        {spans.map((part) => {
          if (part.removed) return <del key={part.start}>{part.value}</del>;
          if (part.added) return <ins key={part.start}>{part.value}</ins>;
          return part.value;
        })}
      </p>
    </>
  );
}

export default function RevisionDiff({
  item,
  items,
}: {
  item: Revision;
  items: Revision[];
}) {
  const { base } = useProject();
  const [compare, setCompare] = useState(0);
  const other = items.find((revision) => revision.version === compare);
  const [before, after] =
    other && other.version < item.version ? [other, item] : [item, other];
  if (items.length < 2) return null;
  const codes = new Set([
    ...Object.keys(before.referenceVersions),
    ...Object.keys(after?.referenceVersions ?? {}),
  ]);
  const changes = [...codes].filter(
    (code) => before.referenceVersions[code] !== after?.referenceVersions[code],
  );
  function reference(revision: Revision, code: string) {
    const version = revision.referenceVersions[code];
    if (!version)
      return revision.body.includes(`[${code}]`) ? "未记录版本" : "未引用";
    return (
      <Link href={`${base}/requirements/${code}?version=${version}`}>
        v{version}
      </Link>
    );
  }
  return (
    <>
      <label>
        对比另一份快照
        <select
          value={compare}
          onChange={(event) => setCompare(Number(event.target.value))}
        >
          <option value={0}>不对比</option>
          {items
            .filter((revision) => revision.version !== item.version)
            .map((revision) => (
              <option key={revision.version} value={revision.version}>
                v{revision.version} · {revision.title}
              </option>
            ))}
        </select>
      </label>
      {after && (
        <article aria-label="文档版本差异">
          <h3>
            v{before.version} → v{after.version}
          </h3>
          {before.title !== after.title && (
            <>
              <b>标题变化</b>
              <ChangedText before={before.title} after={after.title} />
            </>
          )}
          {before.body !== after.body ? (
            <>
              <b>正文变化</b>
              <ChangedText before={before.body} after={after.body} />
            </>
          ) : (
            <p>
              {JSON.stringify(before.content) !== JSON.stringify(after.content)
                ? "正文文字相同，格式或节点结构已变化。"
                : "正文没有变化。"}
            </p>
          )}
          {changes.length > 0 && <b>引用版本变化</b>}
          {changes.map((code) => (
            <div className="filters" key={code}>
              {code} · {reference(before, code)} → {reference(after, code)}
            </div>
          ))}
        </article>
      )}
    </>
  );
}
