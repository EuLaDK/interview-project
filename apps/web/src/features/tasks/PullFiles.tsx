import { useState } from "react";
import { request } from "@/lib/api/client";

type Preview = {
  page: number;
  base: string;
  head: string;
  total: number;
  items: {
    filename: string;
    additions: number;
    deletions: number;
    patch?: string;
    truncated?: boolean;
  }[];
};

export default function PullFiles({ url }: { url: string }) {
  const [preview, setPreview] = useState<Preview>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  async function load(page?: number) {
    if (preview && !page) {
      setPreview(undefined);
      return;
    }
    setBusy(true);
    setError("");
    try {
      const settings = await request<{
        repository?: string;
        readCode?: boolean;
      }>("/github/connection");
      const [repo, num] = url
        .replace("https://github.com/", "")
        .split("/pull/");
      if (
        !repo ||
        !num ||
        !settings.readCode ||
        settings.repository?.toLowerCase() !== repo.toLowerCase() ||
        !/^\d+$/.test(num)
      )
        throw new Error("请在项目设置中核对仓库和 PR 读取授权。");
      const query =
        page && preview
          ? "?" +
            new URLSearchParams({
              page: String(page),
              head: preview.head,
              base: preview.base,
            })
          : "";
      setPreview(await request<Preview>(`/github/pulls/${num}/files${query}`));
    } catch (e) {
      setPreview(undefined);
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <button type="button" disabled={busy} onClick={() => load()}>
        {preview ? "收起文件差异" : busy ? "正在读取…" : "查看文件差异"}
      </button>
      {error && <p role="alert">{error}</p>}
      {preview && (
        <section aria-label="PR 文件差异">
          <p>
            当前提交 {preview.head.slice(0, 12)} · 共 {preview.total} 个文件，第{" "}
            {preview.page} 页。仅供人工核对，代码变化不能证明测试已覆盖。
          </p>
          {preview.items.map((file) => (
            <details key={file.filename}>
              <summary>
                {file.filename} · +{file.additions} −{file.deletions}
              </summary>
              {file.patch ? (
                <pre style={{ overflow: "auto", maxHeight: 360 }}>
                  {file.patch}
                </pre>
              ) : (
                <p>GitHub 未提供此文件的差异片段。</p>
              )}
              {file.truncated && <p>片段已截断，请打开原 PR 核对全文。</p>}
            </details>
          ))}
          {preview.page > 1 && (
            <button
              type="button"
              disabled={busy}
              onClick={() => load(preview.page - 1)}
            >
              上一页文件
            </button>
          )}
          {preview.page * 30 < Math.min(preview.total, 3000) && (
            <button
              type="button"
              disabled={busy}
              onClick={() => load(preview.page + 1)}
            >
              下一页文件
            </button>
          )}
          {preview.total > 3000 && (
            <p>GitHub 接口只提供前 3000 个文件，完整差异请查看原 PR。</p>
          )}
        </section>
      )}
    </>
  );
}
