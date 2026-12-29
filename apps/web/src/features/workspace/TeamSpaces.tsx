import { useEffect, useState } from "react";
import { request } from "@/lib/api/client";
import ModelPolicy from "./ModelPolicy";

export type Team = {
  code: string;
  name: string;
  role: string;
  version: number;
};
type Member = { email: string; role: string; version: number };
const roles: Record<string, string> = {
  Owner: "负责人",
  Admin: "管理员",
  Member: "成员",
};

export default function TeamSpaces({
  teams,
  onChange,
}: {
  teams: Team[];
  onChange: (teams: Team[]) => void;
}) {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    let active = true;
    request<Team[]>("/workspaces")
      .then((items) => {
        if (active) onChange(items);
      })
      .catch((e) => {
        if (active) setError(e.message);
      });
    return () => {
      active = false;
    };
  }, [onChange]);
  return (
    <section aria-label="团队空间">
      <h2>团队空间</h2>
      {teams.map((team) => (
        <TeamPanel key={team.code} team={team} />
      ))}
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          const form = e.currentTarget;
          setBusy(true);
          setError("");
          try {
            const created = await request<Team>("/workspaces", {
              name: new FormData(form).get("name"),
            });
            onChange([...teams, created]);
            form.reset();
          } catch (e) {
            setError((e as Error).message);
          } finally {
            setBusy(false);
          }
        }}
      >
        <label>
          团队名称
          <input name="name" required maxLength={80} />
        </label>
        <button type="submit" disabled={busy}>
          创建团队空间
        </button>
      </form>
      {error && <p role="alert">{error}</p>}
    </section>
  );
}

function TeamPanel({ team }: { team: Team }) {
  const [open, setOpen] = useState(false);
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>
        {team.name} · {team.code} · {roles[team.role]}
      </summary>
      {team.role === "Member" ? (
        <p>可查看团队内部项目与单独授权的项目。</p>
      ) : (
        open && <TeamMembers team={team} />
      )}
      {open && <ModelPolicy team={team} />}
    </details>
  );
}

function TeamMembers({ team }: { team: Team }) {
  const [members, setMembers] = useState<Member[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const endpoint = "/workspaces/" + team.code + "/members";
  useEffect(() => {
    let active = true;
    request<Member[]>(endpoint)
      .then((data) => {
        if (active) setMembers(data);
      })
      .catch((e) => {
        if (active) setError(e.message);
      });
    return () => {
      active = false;
    };
  }, [endpoint]);
  return (
    <>
      <p>
        团队角色与项目权限独立。加入团队不会自动获得私有项目权限，移出团队也不会撤销单独授予的项目权限。
      </p>
      {members.map((member) => (
        <p key={member.email}>
          {member.email} · {roles[member.role]}
        </p>
      ))}
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          const data = new FormData(e.currentTarget);
          setBusy(true);
          setError("");
          try {
            await request(endpoint, {
              email: data.get("email"),
              role: data.get("role"),
              expectedVersion: members[0]?.version,
            });
          } catch (e) {
            setError((e as Error).message);
          } finally {
            try {
              setMembers(await request<Member[]>(endpoint));
            } catch (e) {
              setMembers([]);
              setError((e as Error).message);
            }
            setBusy(false);
          }
        }}
      >
        <label>
          团队成员邮箱
          <input type="email" name="email" required />
        </label>
        <label>
          团队角色
          <select name="role">
            <option value="Member">成员</option>
            {team.role === "Owner" && <option value="Admin">管理员</option>}
            <option value="Remove">移出团队</option>
          </select>
        </label>
        <button type="submit" disabled={!members.length || busy}>
          保存团队角色
        </button>
      </form>
      {team.role === "Owner" && <Recovery team={team} members={members} />}
      {error && <p role="alert">{error}</p>}
    </>
  );
}

type Unmanaged = { code: string; version: number };

function Recovery({ team, members }: { team: Team; members: Member[] }) {
  const [items, setItems] = useState<Unmanaged[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const endpoint = "/workspaces/" + team.code + "/unmanaged";
  async function update(item?: Unmanaged, email?: string) {
    if (
      item &&
      !window.confirm(
        `确认将项目 ${item.code} 的负责人设为 ${email}？接收人可查看项目并管理成员和预算。此次操作将留痕。`,
      )
    )
      return;
    setBusy(true);
    setMessage("");
    try {
      if (item) {
        await request(
          endpoint,
          { code: item.code, email, expectedVersion: item.version },
          "PUT",
        );
        setItems((old) => old.filter((p) => p.code !== item.code));
        setMessage(
          `${item.code} 已交给 ${email}。刷新工作台可查看最新项目列表。`,
        );
      } else {
        const data = await request<Unmanaged[]>(endpoint);
        setItems(data);
        if (!data.length) setMessage("没有需要指定负责人的项目。");
      }
    } catch (err) {
      setItems([]);
      setMessage((err as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section aria-label="恢复项目管理">
      <button type="button" disabled={busy} onClick={() => update()}>
        检查无人管理的项目
      </button>
      <p role="status">{message}</p>
      {items.map((item) => (
        <form
          key={item.code}
          onSubmit={(e) => {
            e.preventDefault();
            update(item, String(new FormData(e.currentTarget).get("email")));
          }}
        >
          <label>
            {item.code} 新负责人
            <select required name="email" defaultValue="">
              <option value="" disabled>
                请选择团队成员
              </option>
              {members.map((m) => (
                <option key={m.email} value={m.email}>
                  {m.email}
                </option>
              ))}
            </select>
          </label>
          <button type="submit" disabled={busy || !members.length}>
            指定负责人
          </button>
        </form>
      ))}
    </section>
  );
}
