import { useState } from "react";
import type { Preview } from "./api";

const fields = [
  ["title", "需求标题"],
  ["description", "需求描述"],
  ["criterion", "验收标准"],
  ["decision", "决策摘要与理由"],
] as const;

export default function PublishPreview({
  preview,
  change,
  back,
  publish,
}: {
  preview: Preview;
  change: (preview: Preview) => void;
  back: () => void;
  publish: () => void;
}) {
  // 只保存可编辑的预览。重新打开或修改任一字段后，都要重新取得本次发布授权。
  const [confirmed, setConfirmed] = useState(false);
  return (
    <>
      <h3>核对公开内容</h3>
      <p>
        请核对四项内容并补充决策理由。发布后清空当前访谈，其他私人讨论仍会保留。新需求仍需送审。
      </p>
      {fields.map(([key, label]) => (
        <label key={key}>
          {label}
          <textarea
            maxLength={key === "title" ? 160 : 12000}
            value={preview[key]}
            onChange={(event) => {
              setConfirmed(false);
              change({ ...preview, [key]: event.target.value });
            }}
          />
        </label>
      ))}
      <label>
        <input
          type="checkbox"
          checked={confirmed}
          onChange={(event) => setConfirmed(event.target.checked)}
        />{" "}
        同意向项目成员公开以上内容
      </label>
      <div className="filters">
        <button type="button" onClick={back}>
          返回访谈
        </button>
        <button
          type="button"
          className="primary"
          disabled={!confirmed || fields.some(([key]) => !preview[key].trim())}
          onClick={publish}
        >
          发布决策并创建草稿
        </button>
      </div>
    </>
  );
}
