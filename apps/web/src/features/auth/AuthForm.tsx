"use client";

import { Waypoints } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import { request } from "@/lib/api/client";

export default function AuthForm({ mode }: { mode: "login" | "register" }) {
  const login = mode === "login";
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [github, setGithub] = useState(false);
  const [binding, setBinding] = useState(false);
  useEffect(() => {
    if (!login) return;
    let active = true;
    const intent = new URLSearchParams(window.location.search).get("github");
    request<{ enabled: boolean; binding: boolean }>("/auth/github/status")
      .then((status) => {
        if (!active) return;
        setGithub(status.enabled);
        setBinding(intent === "bind" && status.binding);
        if (intent === "failed" || (intent === "bind" && !status.binding))
          setError("GitHub 登录未完成，请重新授权。");
      })
      .catch(() => {
        if (active && intent)
          setError("无法确认 GitHub 登录状态，请稍后重试。");
      });
    return () => {
      active = false;
    };
  }, [login]);
  return (
    <main className="auth">
      <section>
        <strong className="brand">
          <Waypoints size={30} /> TracePlan
        </strong>
        <h1>
          {binding
            ? "验证原账号并绑定 GitHub"
            : login
              ? "登录循迹"
              : "注册账号"}
        </h1>
        <p>
          {binding
            ? "GitHub 主邮箱已注册。请输入对应邮箱和原密码，确认后可以用 GitHub 登录。"
            : login
              ? "从一条需求开始，追踪变更、依据和交付。"
              : "注册后拥有个人空间，可创建私有项目。本机首个账号同时获得演示项目。"}
        </p>
        <form
          onSubmit={async (event) => {
            event.preventDefault();
            const body = Object.fromEntries(new FormData(event.currentTarget));
            setBusy(true);
            try {
              await request(
                binding ? "/auth/github/bind" : "/auth/" + mode,
                body,
              );
              window.location.replace("/");
            } catch (error) {
              setError((error as Error).message);
              setBusy(false);
            }
          }}
        >
          <label>
            邮箱
            <input required type="email" name="email" autoComplete="email" />
          </label>
          <label>
            密码
            <input
              required
              type="password"
              name="password"
              minLength={8}
              autoComplete={login ? "current-password" : "new-password"}
              placeholder="至少 8 个字符"
            />
          </label>
          {error && <p role="alert">{error}</p>}
          <button type="submit" disabled={busy} className="primary">
            {binding ? "确认绑定并登录" : login ? "登录" : "注册并进入项目"}
          </button>
        </form>
        {github && !binding && (
          <>
            <a href="/api/v1/auth/github/start">使用 GitHub 登录</a>
            <small>仅读取账号和邮箱，不授权仓库访问。</small>
          </>
        )}
        {binding && (
          <button
            type="button"
            onClick={() => window.location.replace("/login")}
          >
            返回普通登录
          </button>
        )}
        <Link href={login ? "/register" : "/login"}>
          {login ? "首次使用？注册账号" : "已有账号？登录"}
        </Link>
      </section>
    </main>
  );
}
