import { useEffect, useState } from "react";
import { request } from "@/lib/api/client";
import DocumentComments from "./DocumentComments";
import DocumentEditor from "./DocumentEditor";
import DocumentExport from "./DocumentExport";
import RevisionDiff, { type Revision } from "./RevisionDiff";

export default function DocumentHistory({
  id,
  version,
  initial = 0,
}: {
  id: number;
  version: number;
  initial?: number;
}) {
  const [open, setOpen] = useState(initial > 0);
  return (
    <details
      open={open}
      onToggle={(event) => setOpen(event.currentTarget.open)}
    >
      <summary>查看版本历史</summary>
      {open && <RevisionPicker id={id} version={version} initial={initial} />}
    </details>
  );
}

function RevisionPicker({
  id,
  version,
  initial,
}: {
  id: number;
  version: number;
  initial: number;
}) {
  const [items, setItems] = useState<Revision[]>();
  const [selected, setSelected] = useState(initial || version);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let active = true;
    request<Revision[]>(`/documents/${id}/versions`)
      .then((data) => {
        if (active) setItems(data);
      })
      .catch(() => {
        if (active) setFailed(true);
      });
    return () => {
      active = false;
    };
  }, [id]);
  if (failed) return <p role="alert">无法读取历史，请刷新后核对权限。</p>;
  if (!items) return <p>正在读取可见版本…</p>;
  const item = items.find((revision) => revision.version === selected);
  // 每次只挂载一个只读实例。指定版本不可见时不能用最新版代替证据。
  return (
    <>
      <label>
        选择文档快照
        <select
          value={item?.version || ""}
          onChange={(event) => setSelected(Number(event.target.value))}
        >
          {!item && (
            <option value="" disabled>
              该版本不可见
            </option>
          )}
          {items.map((revision) => (
            <option value={revision.version} key={revision.version}>
              v{revision.version}
              {revision.version === version ? " · 当前版本" : ""} ·{" "}
              {revision.title}
            </option>
          ))}
        </select>
      </label>
      {item && (
        <RevisionDiff
          key={`compare-${item.version}`}
          item={item}
          items={items}
        />
      )}
      {item ? (
        <article>
          <h3>
            {item.title} · v{item.version} 保存时的内容
          </h3>
          {item.version !== version && (
            <DocumentExport id={id} version={item.version} />
          )}
          <DocumentEditor
            key={item.version}
            source={item}
            snapshot={item.referenceVersions || {}}
          />
          {item.version !== version && (
            <DocumentComments
              key={`comments-${item.version}`}
              id={id}
              version={item.version}
              body={item.body}
              historical
            />
          )}
        </article>
      ) : (
        <p role="alert">该快照不可见或不存在。</p>
      )}
    </>
  );
}
