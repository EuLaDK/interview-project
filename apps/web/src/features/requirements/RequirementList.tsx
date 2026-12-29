"use client";

import { ChevronRight, Plus, Search } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import BatchDrafts from "./BatchDrafts";
import Interview from "./Interview";
import KnowledgeSearch from "./KnowledgeSearch";
import { deliveryLabel } from "./types";

export default function RequirementList() {
  const { base, project } = useProject();
  const [query, setQuery] = useState("");
  const [searching, setSearching] = useState(false);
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
  const cards = Object.values(project.requirements).filter(
    (card) =>
      (filter === "全部需求" ||
        filter === deliveryLabel(card) ||
        (filter === "变更中" && pending.has(card.id))) &&
      `${card.id} ${card.title} ${card.description}`
        .toLowerCase()
        .includes(query.toLowerCase()),
  );
  return (
    <>
      <div className="row">
        <h1>需求管理</h1>
        <button
          type="button"
          aria-expanded={searching}
          onClick={() => setSearching(!searching)}
        >
          {searching ? "收起检索" : "知识检索"}
        </button>
        {project.role !== "Viewer" && (
          <>
            <Interview key={base + project.email} />
            <Link className="primary" href={base + "/requirements/new"}>
              <Plus size={17} />
              新建需求
            </Link>
          </>
        )}
      </div>
      {searching && <KnowledgeSearch key={base + project.email} />}
      <BatchDrafts />
      <div className="filters">
        {[
          "全部需求",
          "变更中",
          "草稿",
          "已确认",
          "开发中",
          "已完成",
          "已废弃",
        ].map((label) => (
          <button
            type="button"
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
            <small className="push">
              {deliveryLabel(card)}
              {card.delivery &&
                card.acceptanceCriteria.length > 0 &&
                ` · 验收 ${card.passed ?? 0}/${card.acceptanceCriteria.length}`}
              {pending.has(card.id) && " · 变更中"}
            </small>
            <ChevronRight size={16} />
          </Link>
        ))}
      </section>
    </>
  );
}
