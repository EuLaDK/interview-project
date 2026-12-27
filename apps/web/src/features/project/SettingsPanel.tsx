"use client";

import { useCallback, useEffect, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import ModelUsage from "./ModelUsage";

type Member = { email: string; role: string };

export default function SettingsPanel() {
  const { project, busy, run } = useProject();
  const [members, setMembers] = useState<Member[]>([]);
  const [error, setError] = useState("");
  const load = useCallback(
    () => request<Member[]>("/members").then(setMembers),
    [],
  );
  useEffect(() => {
    if (project.role === "Owner")
      load().catch((error) => setError(error.message));
  }, [project.role, load]);
  if (project.role !== "Owner") return <p>仅项目负责人可管理权限。</p>;
  return (
    <section>
      <h1>项目设置</h1>
      <p>
        使用已注册的邮箱添加成员或更改角色。管理员可以答复、审批，成员可以编辑草稿与提案，查看者只读。
      </p>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          const body = Object.fromEntries(new FormData(event.currentTarget));
          run(async () => {
            await request("/members", body);
            await load();
          });
        }}
      >
        <label>
          成员邮箱
          <input name="email" type="email" required />
        </label>
        <label>
          项目角色
          <select name="role" defaultValue="Member">
            <option value="Viewer">查看者</option>
            <option value="Member">成员</option>
            <option value="Admin">管理员</option>
            <option value="Remove">移除项目权限</option>
          </select>
        </label>
        <button type="submit" className="primary" disabled={busy}>
          保存权限
        </button>
      </form>
      {error && <p role="alert">{error}</p>}
      {members.map((member) => (
        <article key={member.email}>
          {member.email} · {member.role}
        </article>
      ))}
      <ModelUsage />
    </section>
  );
}
