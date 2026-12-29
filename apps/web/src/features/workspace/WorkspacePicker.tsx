"use client";

import { Waypoints } from "lucide-react";
import { useEffect, useState } from "react";
import { request } from "@/lib/api/client";
import type { Project } from "@/types/api";
import Inbox from "./Inbox";
import PersonalKeys from "./PersonalKeys";
import TeamSpaces, { type Team } from "./TeamSpaces";

type Summary = Pick<
  Project,
  "workspace" | "workspaceName" | "name" | "role"
> & { code: string; internal: boolean; inherited: boolean };
const address = (item: Summary) => `/w/${item.workspace}/p/${item.code}`;

export default function WorkspacePicker({
  enterSingle = false,
}: {
  enterSingle?: boolean;
}) {
  const [items, setItems] = useState<Summary[]>();
  const [teams, setTeams] = useState<Team[]>([]);
  const [space, setSpace] = useState("");
  const [internal, setInternal] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    let active = true;
    request<Summary[]>("/projects")
      .then((data) => {
        if (!active) return;
        if (enterSingle && data.length === 1 && data[0])
          window.location.replace(address(data[0]));
        else setItems(data);
      })
      .catch((error) => {
        if (active) setError(error.message);
      });
    return () => {
      active = false;
    };
  }, [enterSingle]);
  return (
    <main className="directory">
      <div className="row">
        <strong className="brand">
          <Waypoints /> TracePlan
        </strong>
        <button
          type="button"
          className="push"
          onClick={async () => {
            await request("/auth/logout", {});
            window.location.replace("/login");
          }}
        >
          退出登录
        </button>
      </div>
      <h1>工作台</h1>
      <div className="columns">
        <section>
          <h2>我的项目</h2>
          {error && <p role="alert">{error}</p>}
          {!items && !error && <p>正在核对项目权限…</p>}
          {items?.map((item) => (
            <a className="inbox-item" key={item.code} href={address(item)}>
              <b>{item.name}</b>
              <small>
                {item.workspaceName} · {item.code} · {item.role}
                {item.inherited
                  ? " · 团队只读"
                  : item.internal
                    ? " · 团队内部"
                    : " · 私有"}
              </small>
            </a>
          ))}
          {items && (
            <form
              onSubmit={async (event) => {
                event.preventDefault();
                const data = new FormData(event.currentTarget);
                setBusy(true);
                try {
                  const created = await request<Summary>("/projects", {
                    name: data.get("name"),
                    idea: data.get("idea"),
                    workspace: data.get("workspace"),
                    internal,
                  });
                  window.location.assign(address(created));
                } catch (error) {
                  setError((error as Error).message);
                  setBusy(false);
                }
              }}
            >
              <label>
                项目名称
                <input
                  name="name"
                  maxLength={80}
                  required
                  placeholder="例如：团队知识库"
                />
              </label>
              <label>
                项目想法（可选）
                <textarea
                  name="idea"
                  maxLength={160}
                  placeholder="谁想完成什么事？"
                />
              </label>
              <label>
                所属空间
                <select
                  name="workspace"
                  value={space}
                  onChange={(e) => {
                    setSpace(e.target.value);
                    setInternal(false);
                  }}
                >
                  <option value="">个人空间</option>
                  {teams
                    .filter((team) => team.role !== "Member")
                    .map((team) => (
                      <option key={team.code} value={team.code}>
                        {team.name} · {team.code}
                      </option>
                    ))}
                </select>
              </label>
              {space && (
                <label className="row">
                  <input
                    type="checkbox"
                    checked={internal}
                    onChange={(e) => setInternal(e.target.checked)}
                  />
                  团队内部可见
                </label>
              )}
              <small>
                想法保存在你的私人访谈里，可在项目概览继续补充。
                {internal
                  ? "团队成员可只读访问项目公开资料。"
                  : "项目默认仅创建者可见。"}
              </small>
              <button type="submit" className="primary" disabled={busy}>
                {internal ? "创建内部项目" : "创建私有项目"}
              </button>
            </form>
          )}
        </section>
        {items && (
          <div className="stack">
            <Inbox />
            <TeamSpaces teams={teams} onChange={setTeams} />
            <PersonalKeys />
          </div>
        )}
      </div>
    </main>
  );
}
