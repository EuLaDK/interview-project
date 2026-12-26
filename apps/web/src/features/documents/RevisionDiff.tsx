import Link from "next/link";
import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import type { ProjectDocument } from "@/types/api";

export type Revision = Pick<
  ProjectDocument,
  "version" | "title" | "body" | "content"
> & { referenceVersions: Record<string, number> };

// 保留相同的段首和段尾，仅突出两版之间发生变化的部分。按 Unicode 码点切分，避免拆开表情字符。
function ChangedText({ before, after }: { before: string; after: string }) {
  const previous = Array.from(before);
  const next = Array.from(after);
  let start = 0;
  let end = 0;
  while (start < previous.length && previous[start] === next[start]) start++;
  while (
    end < Math.min(previous.length, next.length) - start &&
    previous.at(-end - 1) === next.at(-end - 1)
  )
    end++;
  const removed = previous.slice(start, previous.length - end).join("");
  const added = next.slice(start, next.length - end).join("");
  return (
    <p className="revision-change">
      {previous.slice(0, start).join("")}
      {removed && <del>{removed}</del>}
      {added && <ins>{added}</ins>}
      {previous.slice(previous.length - end).join("")}
    </p>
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
