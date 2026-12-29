import { useMemo } from "react";
import { textChanges } from "./textChanges";
import "./changed-text.css";

export default function ChangedText({
  before,
  after,
}: {
  before: string;
  after: string;
}) {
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
