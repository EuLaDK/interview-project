import { useEffect, useState } from "react";
import { request } from "@/lib/api/client";

type Connection =
  | { configured: false }
  | {
      configured: true;
      repository: string;
      repositoryId: string;
      webhook: boolean;
      issueSync: boolean;
      readCode: boolean;
    };

export default function RepositoryConnection() {
  const [data, setData] = useState<Connection>();
  const [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    request<Connection>("/github/connection")
      .then((value) => {
        if (active) setData(value);
      })
      .catch((e) => {
        if (active) setError(e.message);
      });
    return () => {
      active = false;
    };
  }, []);
  return (
    <section aria-label="GitHub 仓库配置">
      <h2>GitHub 仓库配置</h2>
      <p>GitHub 登录只用于验证身份。以下状态来自服务器配置，未连接远端核验。</p>
      {error && <p role="alert">{error}</p>}
      {data &&
        (data.configured ? (
          <article>
            <b>
              {data.repository} · ID {data.repositoryId}
            </b>
            <p>
              Webhook 接收 ·{" "}
              {data.webhook ? "已配置，可接收 Issue、合并和检查事件" : "未配置"}
            </p>
            <p>
              Issue 状态同步 ·{" "}
              {data.issueSync ? "已配置，写入前需要项目负责人确认" : "未配置"}
            </p>
            <p>仓库代码读取 · {data.readCode ? "已配置" : "未启用"}</p>
          </article>
        ) : (
          <p>当前项目未配置仓库。仍可手动添加 PR 链接和验收证据。</p>
        ))}
    </section>
  );
}
