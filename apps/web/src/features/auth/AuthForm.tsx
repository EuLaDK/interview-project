"use client";

import { Waypoints } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { request } from "@/lib/api/client";

export default function AuthForm({ mode }: { mode: "login" | "register" }) {
  const login = mode === "login";
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <main className="auth">
      <section>
        <strong className="brand">
          <Waypoints size={30} /> TracePlan
        </strong>
        <h1>{login ? "登录循迹" : "注册账号"}</h1>
        <p>
          {login
            ? "从一条需求开始，追踪变更、依据和交付。"
            : "注册后拥有个人空间，可创建私有项目。本机首个账号同时获得演示项目。"}
        </p>
        <form
          onSubmit={async (event) => {
            event.preventDefault();
            const body = Object.fromEntries(new FormData(event.currentTarget));
            setBusy(true);
            try {
              await request("/auth/" + mode, body);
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
          <button disabled={busy} className="primary">
            {login ? "登录" : "注册并进入项目"}
          </button>
        </form>
        <Link href={login ? "/register" : "/login"}>
          {login ? "首次使用？注册账号" : "已有账号？登录"}
        </Link>
      </section>
    </main>
  );
}
