import { useState } from "react";
import { request } from "@/lib/api/client";

export default function DocumentExport({
  id,
  version,
}: {
  id: number;
  version: number;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function download() {
    setBusy(true);
    setError("");
    try {
      const doc = await request<{
        title: string;
        body: string;
        version: number;
      }>(`/documents/${id}/export?version=${version}`);
      if (doc.version !== version)
        throw new Error("文档版本不一致，请重新核对。");
      const name = `DOC-${id}-v${version}`;
      const link = document.createElement("a");
      const url = URL.createObjectURL(
        new Blob(["\uFEFF", doc.title, "\n", name, "\n\n", doc.body, "\n"], {
          type: "text/plain;charset=utf-8",
        }),
      );
      link.href = url;
      link.download = name + ".txt";
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <button type="button" disabled={busy} onClick={download}>
        导出 v{version} 纯文本
      </button>
      {error && <p role="alert">{error}</p>}
    </>
  );
}
