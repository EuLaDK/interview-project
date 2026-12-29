"use client";

import { useCallback, useEffect, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import ModelUsage from "./ModelUsage";
import RepositoryConnection from "./RepositoryConnection";

type Member = {
  email: string;
  role: string;
  version: number;
  eligible: boolean;
};
type ScopeChange = {
  actor: string;
  internal: boolean;
  changedAt: string;
  version: number;
};
type Change = {
  handedOff: number;
  successor?: string;
  actor: string;
  subject: string;
  oldRole: string;
  newRole: string;
  version: number;
  changedAt: string;
};
const roleNames: Record<string, string> = {
  Owner: "负责人",
  Member: "成员",
  Admin: "管理员",
  Viewer: "查看者",
  Remove: "已移除",
};

export default function SettingsPanel() {
  const { project, busy, run } = useProject();
  const [members, setMembers] = useState<Member[]>([]);
  const [changes, setChanges] = useState<Change[]>([]);
  const [scopes, setScopes] = useState<ScopeChange[]>([]);
  const scopeVersion = project.visibilityVersion;
  useEffect(() => {
    if (project.role !== "Owner" || scopeVersion < 2) return;
    let active = true;
    request<{ items: ScopeChange[] }>("/visibility/history")
      .then(({ items }) => {
        if (active) setScopes(items);
      })
      .catch((err) => {
        if (active) setError(err.message);
      });
    return () => {
      active = false;
    };
  }, [project.role, scopeVersion]);
  const [conflict, setConflict] = useState(false);
  const [email, setEmail] = useState("");
  const [role, setRole] = useState("Member");
  const target = email.trim().toLowerCase();
  const tasks = project.tasks
    .filter(
      (task) => target && task.assignee === target && task.status !== "已完成",
    )
    .sort((a, b) => a.id - b.id);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    const [latest, history] = await Promise.all([
      request<Member[]>("/members"),
      request<{ items: Change[] | null }>("/members/history"),
    ]);
    setMembers(latest);
    setChanges(history.items ?? []);
    setError("");
  }, []);
  useEffect(() => {
    if (project.role === "Owner")
      load().catch((error) => setError(error.message));
  }, [project.role, load]);
  if (project.role !== "Owner") return <p>仅项目负责人可管理权限。</p>;
  return (
    <section>
      <h1>项目设置</h1>
      {(project.teamMember || project.internal || scopeVersion > 1) && (
        <article>
          <b>项目范围 · {project.internal ? "团队内部" : "私有"}</b>
          <p>
            {project.internal
              ? "改为私有后，团队成员失去继承的只读访问，单独授予的项目权限继续有效。"
              : "开放后，团队成员可以查看项目需求、任务、分析、决策、验收记录与项目公开文档。私人及指定成员文档仍按各自授权访问。"}
          </p>
          {(project.teamMember || project.internal) && (
            <button
              type="button"
              disabled={busy}
              onClick={() => {
                if (
                  window.confirm(
                    project.internal
                      ? "确认改为私有项目？"
                      : `确认向「${project.workspaceName}」所有团队成员开放项目只读访问？`,
                  )
                ) {
                  run(() =>
                    request(
                      "/visibility",
                      {
                        internal: !project.internal,
                        expectedVersion: project.visibilityVersion,
                      },
                      "PUT",
                    ),
                  );
                }
              }}
            >
              {project.internal ? "改为私有项目" : "向团队开放只读访问"}
            </button>
          )}
          {scopes.length > 0 && (
            <details>
              <summary>可见范围变更记录（最近 50 次）</summary>
              {scopes.map((item) => (
                <p key={item.version}>
                  {new Date(item.changedAt).toLocaleString()} · {item.actor} ·
                  {item.internal ? " 开放团队只读" : " 收回团队只读"}
                </p>
              ))}
            </details>
          )}
        </article>
      )}
      <p>
        使用已注册的邮箱添加成员或更改角色。管理员可以答复、审批，成员可以编辑草稿与提案，查看者只读。
      </p>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          const body = Object.fromEntries(new FormData(event.currentTarget));
          run(async () => {
            const expectedVersion = members[0]?.version;
            if (!expectedVersion || conflict) return;
            try {
              await request("/members", {
                ...body,
                expectedVersion,
                ...(role === "Remove"
                  ? { tasks: tasks.map(({ id, version }) => ({ id, version })) }
                  : {}),
              });
            } catch (err) {
              setConflict(true);
              throw err;
            } finally {
              await load();
            }
          });
        }}
      >
        <label>
          成员邮箱
          <input
            name="email"
            type="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </label>
        <label>
          项目角色
          <select
            name="role"
            value={role}
            onChange={(e) => setRole(e.target.value)}
          >
            <option value="Viewer">查看者</option>
            <option value="Member">成员</option>
            <option value="Admin">管理员</option>
            <option value="Remove">移除项目权限</option>
          </select>
        </label>
        {role === "Remove" && (
          <fieldset key={target}>
            <legend>交接 {tasks.length} 项未完成任务</legend>
            {tasks.map((task) => (
              <p key={task.id}>
                T-{task.id} · {task.title} · {task.status}
              </p>
            ))}
            {!!tasks.length && (
              <label>
                交接给
                <select name="successor" defaultValue="">
                  <option value="">暂时取消分配</option>
                  {members
                    .filter(
                      (item) => item.email !== target && item.role !== "Viewer",
                    )
                    .map((item) => (
                      <option key={item.email}>{item.email}</option>
                    ))}
                </select>
              </label>
            )}
            <p>
              已完成任务保留原负责人。
              {project.internal
                ? "移除项目角色后，仍在团队中的成员保留只读访问。"
                : "保存后该成员失去本项目访问权限。"}
            </p>
          </fieldset>
        )}
        <button
          type="submit"
          className="primary"
          disabled={busy || !members.length || conflict}
        >
          保存权限
        </button>
      </form>
      {error && <p role="alert">{error}</p>}
      {conflict && (
        <button
          type="button"
          disabled={busy}
          onClick={async () => {
            try {
              await load();
              setConflict(false);
            } catch (err) {
              setError((err as Error).message);
            }
          }}
        >
          已核对成员列表，继续编辑
        </button>
      )}
      {members.map((member) => (
        <article key={member.email}>
          {member.email} · {roleNames[member.role]}
          {member.eligible && (
            <button
              type="button"
              disabled={busy || conflict}
              onClick={() => {
                if (
                  !window.confirm(
                    `将「${project.name}」转交给 ${member.email}？对方将管理成员与预算，你将成为项目管理员。任务分配保持不变。`,
                  )
                )
                  return;
                run(async () => {
                  try {
                    await request(
                      "/owner",
                      { email: member.email, expectedVersion: member.version },
                      "PUT",
                    );
                  } catch (err) {
                    setConflict(true);
                    await load();
                    throw err;
                  }
                });
              }}
            >
              转交给 {member.email}
            </button>
          )}
        </article>
      ))}
      <details>
        <summary>最近权限变更（{changes.length}）</summary>
        {!changes.length && <p>暂无变更记录。</p>}
        {changes.map((change) => (
          <article key={change.version}>
            <b>
              {change.subject} · {roleNames[change.oldRole] ?? "未加入"} →{" "}
              {roleNames[change.newRole]}
            </b>
            <p>
              {change.actor} ·{" "}
              {new Date(change.changedAt).toLocaleString("zh-CN")} · v
              {change.version}
            </p>
            {change.handedOff > 0 && (
              <p>
                {change.handedOff} 项任务 · {change.successor ?? "已取消分配"}
              </p>
            )}
          </article>
        ))}
      </details>
      <ModelUsage />
      <RepositoryConnection />
    </section>
  );
}
