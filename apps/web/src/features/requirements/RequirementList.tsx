"use client";

import { ChevronRight, Plus, Search } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";

export default function RequirementList() {
  const { base, project } = useProject();
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState("全部需求");
  const pending = new Set(
    project.reports
      .filter((report) => ["WAITING", "READY"].includes(report.status))
      .flatMap((report) =>
        report.groups.flatMap((group) =>
          group.changes.map((change) => change.resourceId),
        ),
      ),
  );
  const status = (id: string) =>
    pending.has(id)
      ? "变更中"
      : project.requirements[id]?.status === "DRAFT"
        ? "草稿"
        : "已确认";
  const cards = Object.values(project.requirements).filter(
    (card) =>
      (filter === "全部需求" || filter === status(card.id)) &&
      `${card.id} ${card.title} ${card.description}`
        .toLowerCase()
        .includes(query.toLowerCase()),
  );
  return (
    <>
      <div className="row">
        <h1>需求管理</h1>
        {project.role !== "Viewer" && (
          <Link className="primary push" href={base + "/requirements/new"}>
            <Plus size={17} />
            新建需求
          </Link>
        )}
      </div>
      <div className="filters">
        {["全部需求", "变更中", "草稿", "已确认"].map((label) => (
          <button
            key={label}
            aria-pressed={filter === label}
            onClick={() => setFilter(label)}
          >
            {label}
          </button>
        ))}
      </div>
      <label className="row">
        <Search size={18} />
        <input
          aria-label="搜索需求"
          placeholder="搜索编号、标题或描述"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
      </label>
      <section className="list">
        {!cards.length && <p>没有符合条件的需求</p>}
        {cards.map((card) => (
          <Link key={card.id} href={`${base}/requirements/${card.id}`}>
            <code>{card.id}</code>
            <b>{card.title}</b>
            <span>v{card.version}</span>
            <small className="push">{status(card.id)}</small>
            <ChevronRight size={16} />
          </Link>
        ))}
      </section>
    </>
  );
}
