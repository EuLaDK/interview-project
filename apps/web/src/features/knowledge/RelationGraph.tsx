"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import type { Card } from "@/features/requirements/types";
import { request } from "@/lib/api/client";
import GraphCanvas from "./GraphCanvas";
import RelationManager from "./RelationManager";
import { type GraphData, neighbors } from "./relations";

export default function RelationGraph() {
  const { base, project } = useProject();
  const router = useRouter();
  const params = useSearchParams();
  const cards = Object.values(project.requirements);
  const current =
    cards.find((item) => item.id === params.get("code")) ?? cards[0];
  if (!current)
    return (
      <>
        <h1>知识图谱</h1>
        <p>保存第一条需求后，可以在这里查看它的引用和任务。</p>
        <Link href={base + "/requirements"}>需求管理</Link>
      </>
    );
  const versions = [
    current,
    ...project.history.filter((item) => item.id === current.id),
  ];
  const version = Number(params.get("version")) || current.version;
  const card = versions.find((item) => item.version === version);
  return (
    <>
      <h1>知识图谱</h1>
      <div className="filters">
        <label>
          中心需求
          <select
            value={current.id}
            onChange={(event) =>
              router.replace(`${base}/graph?code=${event.target.value}`)
            }
          >
            {cards.map((item) => (
              <option key={item.id} value={item.id}>
                {item.id} · {item.title}
              </option>
            ))}
          </select>
        </label>
        <label>
          需求版本
          <select
            value={version}
            onChange={(event) =>
              router.replace(
                `${base}/graph?code=${current.id}&version=${event.target.value}`,
              )
            }
          >
            {versions.map((item) => (
              <option key={item.version} value={item.version}>
                v{item.version}
                {item === current ? " · 当前" : " · 历史"}
              </option>
            ))}
          </select>
        </label>
      </div>
      {card ? (
        <VersionGraph
          key={`${base}-${card.id}-${version}-${project.email}`}
          card={card}
          currentVersion={current.version}
        />
      ) : (
        <p role="alert">找不到该需求版本。</p>
      )}
    </>
  );
}

function VersionGraph({
  card,
  currentVersion,
}: {
  card: Card;
  currentVersion: number;
}) {
  const { base, project } = useProject();
  const query = useSearchParams();
  const [selected, setSelected] = useState("center");
  const [reportId, setReportId] = useState(query.get("preview") || "");
  const [data, setData] = useState<GraphData>();
  const [error, setError] = useState("");
  // 切换版本或焦点刷新时重新授权。迟到的旧响应不能覆盖新视图。
  useEffect(() => {
    let active = true;
    setError("");
    request<GraphData>(`/relations/${card.id}?version=${card.version}`)
      .then((graph) => {
        if (!active) return;
        if (graph.currentVersion !== currentVersion)
          setError("需求版本已变化，请刷新后查看。");
        else setData(graph);
      })
      .catch((error) => {
        if (active) setError(error.message);
      });
    return () => {
      active = false;
    };
  }, [card, currentVersion]);
  if (error)
    return (
      <p role="alert">
        {error}{" "}
        <button type="button" onClick={() => location.reload()}>
          刷新
        </button>
      </p>
    );
  if (!data) return <p role="status">正在读取可见关系…</p>;
  const history = card.version !== currentVersion;
  const reports = project.reports.filter(
    (item) =>
      !history &&
      item.requirementId === card.id &&
      item.baseVersion === card.version &&
      ["READY", "WAITING"].includes(item.status),
  );
  const preview = reports.find((item) => item.id === reportId);
  const items = neighbors(card, data, project, preview);
  const detail = items.find((item) => item.id === selected);
  return (
    <>
      {!!reports.length && (
        <label>
          变更预览
          <select
            value={preview?.id || ""}
            onChange={(event) => {
              setReportId(event.target.value);
              setSelected("center");
            }}
          >
            <option value="">当前关系</option>
            {reports.map((item) => (
              <option key={item.id} value={item.id}>
                {item.id} ·{" "}
                {item.retireReason
                  ? `废弃 · ${item.retireReason.slice(0, 48)}`
                  : item.proposedDescription.slice(0, 48)}
              </option>
            ))}
          </select>
        </label>
      )}
      <p>
        {history
          ? "仅展示有版本依据的历史关联。早期未记录的关系无法还原。"
          : preview
            ? "虚线标记待复核或拟变动的关联，审批前不会写入正式关系。"
            : "箭头从引用方指向依据。点击节点或连线查看证据。"}
      </p>
      {preview && (
        <Link href={`${base}/analyses/${preview.id}`}>
          返回分析报告 · {preview.id}
        </Link>
      )}
      {preview?.retireReason && (
        <p>
          废弃理由 · {preview.retireReason}。请核对仍引用此需求的文档和任务。
        </p>
      )}
      {items.length > 0 ? (
        <GraphCanvas
          key={preview?.id || "saved"}
          card={card}
          items={items}
          selected={selected}
          onSelect={setSelected}
        />
      ) : (
        <p>此版本暂无可见关联。</p>
      )}
      <section className="graph-evidence">
        <h2>关系依据</h2>
        <label>
          查看关联
          <select
            value={detail?.id || "center"}
            onChange={(event) => setSelected(event.target.value)}
          >
            <option value="center">
              {card.id} v{card.version} · {card.title}
            </option>
            {items.map((item) => (
              <option key={item.id} value={item.id}>
                {item.status} · {item.label} · {item.title}
              </option>
            ))}
          </select>
        </label>
        {detail && (
          <b>
            {detail.incoming
              ? `${detail.title} → ${card.id}`
              : `${card.id} → ${detail.title}`}
          </b>
        )}
        <p>{detail?.evidence || card.description}</p>
        <div className="filters">
          <Link
            href={
              base +
              (detail?.path ??
                `/requirements/${card.id}?version=${card.version}`)
            }
          >
            打开依据
          </Link>
          {detail?.focus && (
            <Link href={base + detail.focus}>以此需求为中心</Link>
          )}
        </div>
      </section>
      {!preview && <RelationManager card={card} graph={data} />}
    </>
  );
}
