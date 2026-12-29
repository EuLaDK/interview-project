import { useState } from "react";
import { request } from "@/lib/api/client";

type Entry = {
  provider: string;
  version: number;
  mask: string;
  updatedAt: string;
};
type Storage = { enabled: boolean; items: Entry[] };
export default function PersonalKeys() {
  const [data, setData] = useState<Storage>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [provider, setProvider] = useState("openai");
  const saved = data?.items.find((item) => item.provider === provider);
  async function refresh() {
    setBusy(true);
    try {
      setData(await request<Storage>("/model-keys"));
    } catch (e) {
      setData(undefined);
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function change(secret?: string) {
    setBusy(true);
    setError("");
    try {
      await request(
        "/model-keys",
        { provider, expectedVersion: saved?.version ?? 0, secret },
        secret ? "PUT" : "DELETE",
      );
    } catch (e) {
      setError((e as Error).message);
    } finally {
      await refresh();
    }
  }
  return (
    <details
      onToggle={(e) => {
        if (e.currentTarget.open) {
          setError("");
          refresh();
        } else setData(undefined);
      }}
    >
      <summary>个人模型密钥</summary>
      <p>仅本人可管理。保存不会自动授权团队使用，也不会发起付费调用。</p>
      {error && <p role="alert">{error}</p>}
      {data && (
        <>
          {!data.enabled && <p>服务器未配置密钥加密，暂不可保存。</p>}
          <label>
            密钥供应商
            <select
              value={provider}
              disabled={busy}
              onChange={(e) => {
                setProvider(e.target.value);
                setError("");
              }}
            >
              <option value="openai">OpenAI</option>
              <option value="anthropic">Anthropic</option>
              <option value="deepseek">DeepSeek</option>
            </select>
          </label>
          {saved ? (
            <p>
              {saved.mask} · {new Date(saved.updatedAt).toLocaleString()}
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  if (
                    window.confirm(
                      `从循迹删除 ${provider} 密钥 ${saved.mask}？如需吊销，请同时到供应商处操作。`,
                    )
                  )
                    change();
                }}
              >
                删除个人密钥
              </button>
            </p>
          ) : (
            <p>尚未保存该供应商的密钥。</p>
          )}
          {data.enabled && (
            <form
              key={provider}
              onSubmit={(e) => {
                e.preventDefault();
                if (
                  saved &&
                  !window.confirm(`确认替换 ${provider} 密钥 ${saved.mask}？`)
                )
                  return;
                const value = String(
                  new FormData(e.currentTarget).get("secret"),
                );
                e.currentTarget.reset();
                change(value);
              }}
            >
              <label>
                输入新的密钥
                <input
                  required
                  type="password"
                  autoComplete="off"
                  name="secret"
                  minLength={12}
                  maxLength={512}
                  disabled={busy}
                />
              </label>
              <button type="submit" disabled={busy}>
                {saved ? "替换个人密钥" : "保存个人密钥"}
              </button>
            </form>
          )}
        </>
      )}
    </details>
  );
}
