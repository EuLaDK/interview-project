"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useRef, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import type { ProjectDocument as DocumentData } from "@/types/api";
import DocumentHistory from "./DocumentHistory";

const scopes = {
  PROJECT: "项目全员",
  MANAGERS: "仅项目管理者",
  PRIVATE: "仅本人",
  SELECTED: "指定成员",
};

export default function ProjectDocument() {
  const query = useSearchParams();
  const { base, project } = useProject();
  return (
    <DocumentPage
      key={JSON.stringify([base, project.email, query.toString()])}
      requestedId={Number(query.get("id"))}
      requestedVersion={Number(query.get("version"))}
    />
  );
}

function DocumentPage({
  requestedId,
  requestedVersion,
}: {
  requestedId: number;
  requestedVersion: number;
}) {
  const { base, project, run, busy } = useProject();
  const [selected, setSelected] = useState(requestedId);
  const [draft, setDraft] = useState<DocumentData>();
  const area = useRef<HTMLTextAreaElement>(null);
  const current =
    project.documents.find((item) => item.id === selected) ||
    (selected ? undefined : project.documents[0]);
  const editable = project.role !== "Viewer";
  // 焦点刷新后若失去该文档的权限，不再显示之前打开的编辑内容。
  const original = project.documents.find((d) => d.id === draft?.id);
  const canEdit = (doc: DocumentData) =>
    editable && (doc.visibility !== "SELECTED" || doc.manage);
  if (draft?.id && (!original || !canEdit(original)))
    return (
      <section>
        <p>文档权限已变化，请返回列表。</p>
        <button type="button" onClick={() => setDraft(undefined)}>
          返回列表
        </button>
      </section>
    );
  if (draft && editable)
    return (
      <section>
        <h1>{draft.id ? "编辑文档" : "新建文档"}</h1>
        <form
          onSubmit={async (event) => {
            event.preventDefault();
            const { id, version, title, body } = draft;
            const result = await run(() =>
              request<{ id: number }>(
                id ? "/documents/" + id : "/documents",
                {
                  title,
                  body,
                  expectedVersion: version,
                  ...(draft.manage
                    ? {
                        visibility: draft.visibility,
                        readers:
                          draft.visibility === "SELECTED" ? draft.readers : [],
                      }
                    : {}),
                },
                id ? "PATCH" : "POST",
              ),
            );
            if (result) {
              setSelected(result.id);
              setDraft(undefined);
            }
          }}
        >
          <label>
            文档名称
            <input
              value={draft.title}
              required
              maxLength={160}
              onChange={(event) =>
                setDraft({ ...draft, title: event.target.value })
              }
            />
          </label>
          {draft.manage && (
            <>
              <label>
                可见范围
                <select
                  value={draft.visibility}
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      visibility: event.target
                        .value as DocumentData["visibility"],
                    })
                  }
                >
                  {Object.entries(scopes)
                    .filter(
                      ([key]) =>
                        key !== "MANAGERS" ||
                        ["Admin", "Owner"].includes(project.role),
                    )
                    .map(([key, label]) => (
                      <option key={key} value={key}>
                        {label}
                      </option>
                    ))}
                </select>
              </label>
              {draft.visibility === "SELECTED" && (
                <label>
                  指定成员邮箱（逗号分隔，成员仅可阅读）
                  <input
                    required
                    value={draft.readers.join(",")}
                    onChange={(event) =>
                      setDraft({
                        ...draft,
                        readers: event.target.value.split(/[,，]/),
                      })
                    }
                  />
                </label>
              )}
              {original && original.visibility !== draft.visibility && (
                <p role="alert">
                  保存后，文档全文将按「{scopes[draft.visibility]}」共享。
                </p>
              )}
            </>
          )}
          <label>
            插入需求卡片
            <select
              value=""
              onChange={(event) => {
                const input = area.current;
                if (!input || !event.target.value) return;
                const tag = `[${event.target.value}]`;
                const start = input.selectionStart;
                setDraft({
                  ...draft,
                  body:
                    draft.body.slice(0, start) +
                    tag +
                    draft.body.slice(input.selectionEnd),
                });
                requestAnimationFrame(() => {
                  input.focus();
                  input.setSelectionRange(
                    start + tag.length,
                    start + tag.length,
                  );
                });
              }}
            >
              <option value="">在光标处插入引用…</option>
              {Object.values(project.requirements).map((card) => (
                <option key={card.id} value={card.id}>
                  {card.id} · {card.title}
                </option>
              ))}
            </select>
          </label>
          <label>
            正文
            <textarea
              ref={area}
              rows={12}
              required
              maxLength={50000}
              value={draft.body}
              onChange={(event) =>
                setDraft({ ...draft, body: event.target.value })
              }
            />
          </label>
          {draft.id === current?.id && current.version !== draft.version && (
            <article>
              <b>
                {current.title} · v{current.version}
              </b>
              <p>{current.body}</p>
              <button
                type="button"
                onClick={() => setDraft({ ...draft, version: current.version })}
              >
                核对完成，基于此版本继续修改
              </button>
            </article>
          )}
          <div className="row">
            <button type="submit" className="primary" disabled={busy}>
              保存文档
            </button>
            <button type="button" onClick={() => setDraft(undefined)}>
              取消
            </button>
          </div>
        </form>
      </section>
    );

  return (
    <>
      <div className="row">
        <h1>项目文档</h1>
        {editable && (
          <button
            type="button"
            className="primary push"
            onClick={() =>
              setDraft({
                id: 0,
                version: 0,
                title: "",
                body: "",
                visibility: "PROJECT",
                manage: true,
                readers: [],
              })
            }
          >
            新建文档
          </button>
        )}
      </div>
      <div className="columns">
        <section>
          <h2>团队文档</h2>
          {project.documents.map((item) => (
            <button
              type="button"
              key={item.id}
              aria-pressed={item.id === current?.id}
              onClick={() => setSelected(item.id)}
            >
              {item.title}
            </button>
          ))}
        </section>
        {!current && !!selected && <p role="alert">文档不可见或已移除。</p>}
        {current && (
          <section>
            <div className="row">
              <small>
                v{current.version} · {scopes[current.visibility]}
              </small>
              {canEdit(current) && (
                <button
                  type="button"
                  className="push"
                  onClick={() => setDraft(current)}
                >
                  编辑文档
                </button>
              )}
            </div>
            <h2>{current.title}</h2>
            {requestedId === current.id &&
              requestedVersion > 0 &&
              requestedVersion !== current.version && (
                <p role="alert">
                  文档已更新，下方为当前内容。请在历史中核对引用版本。
                </p>
              )}
            <DocumentHistory
              key={`${current.id}-${current.version}`}
              id={current.id}
              version={current.version}
            />
            {/* 只按编号解析需求引用，其余文字由 React 转义，不执行用户输入的 HTML。 */}
            {current.body.split(/(\[REQ-\d+\])/g).map((part, index) => {
              const fragment = `${current.id}-${current.version}-${index}`;
              if (index % 2 === 0)
                return part.trim() && <p key={fragment}>{part.trim()}</p>;
              const card = project.requirements[part.slice(1, -1)];
              return card ? (
                <article key={fragment}>
                  <Link href={base + "/requirements/" + card.id}>
                    {card.id} · {card.title} · v{card.version}{" "}
                    {card.status === "DRAFT" && "草稿"}
                  </Link>
                  <p>{card.description}</p>
                  {Array.from(new Set(card.acceptanceCriteria)).map((text) => (
                    <p key={text}>✓ {text}</p>
                  ))}
                </article>
              ) : (
                <p key={fragment}>引用不可用</p>
              );
            })}
          </section>
        )}
      </div>
    </>
  );
}
