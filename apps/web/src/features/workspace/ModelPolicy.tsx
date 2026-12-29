import { useEffect, useState } from "react";
import { request } from "@/lib/api/client";
import type { Team } from "./TeamSpaces";

type Policy = { providers: string[]; personalKeys: boolean; version: number };
type Change = Policy & { actor: string; changedAt: string };

export default function ModelPolicy({ team }: { team: Team }) {
  const path = `/workspaces/${team.code}/model-policy`;
  const [policy, setPolicy] = useState<Policy>();
  const [history, setHistory] = useState<Change[]>();
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    let active = true;
    request<Policy>(path)
      .then((p) => {
        if (active) setPolicy(p);
      })
      .catch((e) => {
        if (active) setError(e.message);
      });
    return () => {
      active = false;
    };
  }, [path]);
  return (
    <details>
      <summary>团队模型策略</summary>
      <p>
        本地规则免费。勾选供应商只设置使用范围，当前不会发送数据或产生费用。个人密钥还需要持有人授权。
      </p>
      {policy && (
        <form
          key={policy.version}
          onSubmit={async (e) => {
            e.preventDefault();
            const data = new FormData(e.currentTarget);
            setBusy(true);
            setError("");
            setMessage("");
            try {
              const saved = await request<Policy>(
                path,
                {
                  providers: data.getAll("providers"),
                  personalKeys: data.has("personalKeys"),
                  expectedVersion: policy.version,
                },
                "PUT",
              );
              setPolicy(saved);
              setHistory(undefined);
              setMessage(`已保存团队策略 v${saved.version}`);
            } catch (err) {
              setError((err as Error).message);
            } finally {
              setBusy(false);
            }
          }}
        >
          <fieldset disabled={busy || team.role === "Member"}>
            <legend>允许的外部供应商 · v{policy.version}</legend>
            {["OpenAI", "DeepSeek", "Anthropic"].map((name) => (
              <label key={name}>
                <input
                  name="providers"
                  type="checkbox"
                  value={name.toLowerCase()}
                  defaultChecked={policy.providers.includes(name.toLowerCase())}
                />
                {name}
              </label>
            ))}
            <label>
              <input
                type="checkbox"
                name="personalKeys"
                defaultChecked={policy.personalKeys}
              />
              允许使用个人密钥
            </label>
            {team.role !== "Member" && (
              <button type="submit">保存团队模型策略</button>
            )}
          </fieldset>
        </form>
      )}
      {message && <p role="status">{message}</p>}
      {policy?.personalKeys && <KeyGrants key={policy.version} team={team} />}
      {team.role !== "Member" && (
        <button
          type="button"
          disabled={busy}
          onClick={async () => {
            if (history) {
              setHistory(undefined);
              return;
            }
            setBusy(true);
            try {
              setHistory(await request<Change[]>(path + "/history"));
            } catch (err) {
              setError((err as Error).message);
            } finally {
              setBusy(false);
            }
          }}
        >
          {history ? "收起策略记录" : "查看最近 50 次策略变更"}
        </button>
      )}
      {history?.length === 0 && <p>暂无策略变更。</p>}
      {history?.map((item) => (
        <p key={item.version}>
          v{item.version} · {item.actor} ·{" "}
          {new Date(item.changedAt).toLocaleString()} ·{" "}
          {item.providers.join("、") || "仅本地规则"} ·{" "}
          {item.personalKeys ? "允许个人密钥" : "禁用个人密钥"}
        </p>
      ))}
      {error && (
        <p role="alert">{error} 请收起团队后重新展开，查看最新设置。</p>
      )}
    </details>
  );
}

type Grant = {
  provider: string;
  mask: string;
  revision: number;
  keyVersion: number;
  policyVersion: number;
  active: boolean;
};
function KeyGrants({ team }: { team: Team }) {
  const [items, setItems] = useState<Grant[]>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const path = `/workspaces/${team.code}/key-grants`;
  async function update(item?: Grant) {
    if (
      item &&
      !item.active &&
      !window.confirm(
        `允许你在「${team.name}」中使用自己的 ${item.provider} 密钥 ${item.mask}？只有你本人可使用，选用时费用由你承担。团队策略或密钥更新后需重新授权。`,
      )
    )
      return;
    setBusy(true);
    setError("");
    try {
      if (item) {
        const { provider, keyVersion, policyVersion, revision, active } = item;
        await request(
          path,
          { provider, keyVersion, policyVersion, revision, active: !active },
          "PUT",
        );
      }
      setItems(await request<Grant[]>(path));
    } catch (err) {
      setItems(undefined);
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section aria-label="我的团队密钥授权">
      <button type="button" disabled={busy} onClick={() => update()}>
        查看我的密钥授权
      </button>
      {items?.length === 0 && (
        <p>没有符合团队策略的个人密钥，可在工作台的个人模型密钥中添加。</p>
      )}
      {items?.map((item) => (
        <p key={item.provider}>
          {item.provider} · {item.mask}{" "}
          <button type="button" disabled={busy} onClick={() => update(item)}>
            {item.active ? "撤销授权" : "授权本人使用"} {item.provider}
          </button>
        </p>
      ))}
      {error && <p role="alert">{error}</p>}
    </section>
  );
}
