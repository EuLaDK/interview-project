"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import DecisionLinks from "@/features/project/DecisionLinks";
import { getRequirement, saveDraft } from "./api";
import { type Card, deliveryLabel } from "./types";

const blank: Card = {
  id: "",
  title: "",
  description: "",
  acceptanceCriteria: [],
  version: 0,
  status: "DRAFT",
};

export default function RequirementEditor({ id }: { id: string }) {
  const versions = useSearchParams().getAll("version");
  if (versions.length > 1) return <p role="alert">请只指定一个需求版本。</p>;
  const version = versions[0] ?? null;
  return (
    <RequirementView
      key={JSON.stringify([id, version])}
      id={id}
      version={version}
    />
  );
}

function RequirementView({
  id,
  version,
}: {
  id: string;
  version: string | null;
}) {
  const { base, project, run, busy } = useProject();
  const { history } = project;
  const router = useRouter();
  const latest = project.requirements[id];
  const [editing, setEditing] = useState<Card | undefined>(
    id === "new" ? blank : undefined,
  );
  const [error, setError] = useState("");
  useEffect(() => {
    if (id === "new") return;
    let active = true;
    getRequirement(id, version)
      .then((card) => {
        if (active) setEditing(card);
      })
      .catch((error) => {
        if (active) setError(error.message);
      });
    return () => {
      active = false;
    };
  }, [id, version]);
  if (!editing) return <p>{error || "正在读取需求…"}</p>;
  if (version !== null) {
    const record =
      editing.id === id && editing.version === Number(version)
        ? editing
        : undefined;
    return (
      <section>
        <Link href={base + "/requirements/" + id}>返回当前需求</Link>
        {record ? (
          <>
            <h2>
              {record.title} · {id} v{version}
            </h2>
            <p>{record.description}</p>
            <DecisionLinks card={record} />
            {record.acceptanceCriteria.map((text, index) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: 版本内的验收标准按编号保存，允许相同文本。
              <p key={index}>验收标准 · {text}</p>
            ))}
          </>
        ) : (
          <p>找不到该修订版。</p>
        )}
      </section>
    );
  }
  return (
    <section>
      <Link href={base + "/requirements"}>← 返回需求列表</Link>
      <h2>{editing.id ? `${editing.id} · v${editing.version}` : "新建草稿"}</h2>
      {editing.status === "DRAFT" && project.role !== "Viewer" ? (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            run(() => saveDraft(editing)).then((saved) => {
              if (!saved) return;
              setEditing(saved);
              if (id === "new")
                router.replace(base + "/requirements/" + saved.id);
            });
          }}
        >
          <label>
            标题
            <input
              required
              maxLength={160}
              value={editing.title}
              onChange={(event) =>
                setEditing({ ...editing, title: event.target.value })
              }
            />
          </label>
          <label>
            需求描述
            <textarea
              required
              maxLength={12000}
              value={editing.description}
              onChange={(event) =>
                setEditing({ ...editing, description: event.target.value })
              }
            />
          </label>
          <label>
            验收标准（每行一条）
            <textarea
              value={editing.acceptanceCriteria.join("\n")}
              onChange={(event) =>
                setEditing({
                  ...editing,
                  acceptanceCriteria: event.target.value.split("\n"),
                })
              }
            />
          </label>
          {latest && latest.version !== editing.version && (
            <article>
              当前 v{latest.version} · {latest.title}
              <p>{latest.description}</p>
              {latest.acceptanceCriteria.join(" / ")}
              <button
                type="button"
                onClick={() =>
                  setEditing({ ...editing, version: latest.version })
                }
              >
                以此版本为基础保留我的输入
              </button>
            </article>
          )}
          <button type="submit" className="primary" disabled={busy}>
            保存草稿
          </button>
        </form>
      ) : (
        <>
          <h2>{editing.title}</h2>
          {editing.status === "DEPRECATED" && <p>已废弃 · 仅供历史追溯</p>}
          {editing.delivery && (
            <p>
              {deliveryLabel(editing)} ·{" "}
              <Link
                href={`${base}/acceptance?source=${editing.id}/${editing.version}`}
              >
                查看验收记录（{editing.passed ?? 0}/
                {editing.acceptanceCriteria.length}）
              </Link>
            </p>
          )}
          <p>{editing.description}</p>
          {editing.acceptanceCriteria.map((text, index) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: 版本内的验收标准按编号保存，允许相同文本。
            <p key={index}>验收标准 · {text}</p>
          ))}
        </>
      )}
      {editing.id && <DecisionLinks card={editing} />}
      {editing.id && (
        <Link href={`${base}/graph?code=${editing.id}`}>查看知识图谱</Link>
      )}
      {editing.id &&
        editing.status !== "DEPRECATED" &&
        project.role !== "Viewer" && (
          <Link href={`${base}/analyses/new?target=${editing.id}`}>
            {editing.status === "DRAFT" ? "提交已保存的草稿审核" : "提出变更"}
          </Link>
        )}
      {history
        .filter((card) => card.id === editing.id)
        .map((card) => (
          <details key={card.version}>
            <summary>
              历史版本 v{card.version} · {card.title}
            </summary>
            <p>{card.description}</p>
            {card.acceptanceCriteria.join(" / ")}
          </details>
        ))}
    </section>
  );
}
