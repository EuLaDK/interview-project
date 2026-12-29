import { useRouter } from "next/navigation";
import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import { proposeChange } from "./api";

export default function ChangeProposal({
  target,
  initial,
}: {
  target: string | undefined;
  initial: string | undefined;
}) {
  const { base, project, busy, run } = useProject();
  const cards = Object.values(project.requirements);
  const [id, setId] = useState(
    target || (base.endsWith("/P-1") ? "REQ-008" : cards[0]?.id) || "",
  );
  const [retiring, setRetiring] = useState(false);
  const [reason, setReason] = useState("");
  const original = project.requirements[id];
  const invitation = base.endsWith("/P-1") && id === "REQ-008";
  const [proposal, setProposal] = useState(
    initial ??
      (invitation
        ? "新发邀请链接有效期为 24 小时。"
        : original?.description || ""),
  );
  const router = useRouter();
  if (!original) return <p>先在需求管理中保存一份草稿，再提交分析。</p>;
  const draft = original.status === "DRAFT";
  return (
    <>
      <label>
        目标需求
        <select
          value={id}
          onChange={(event) => {
            const next = event.target.value;
            setId(next);
            setRetiring(false);
            setReason("");
            setProposal(project.requirements[next]?.description || "");
          }}
        >
          {cards.map((card) => (
            <option key={card.id} value={card.id}>
              {card.id} · {card.title}
            </option>
          ))}
        </select>
      </label>
      <small>
        {id} · v{original.version} ·{" "}
        {draft
          ? "草稿待发布"
          : original.status === "DEPRECATED"
            ? "已废弃"
            : "当前生效"}
      </small>
      <p>{original.description}</p>
      {project.role !== "Viewer" && original.status !== "DEPRECATED" && (
        <>
          {!draft && (
            <label>
              <input
                type="checkbox"
                checked={retiring}
                onChange={(e) => setRetiring(e.target.checked)}
              />
              提出废弃
            </label>
          )}
          {retiring ? (
            <label>
              废弃理由
              <textarea
                value={reason}
                maxLength={500}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
          ) : (
            !draft && (
              <label>
                变更提案
                <textarea
                  maxLength={12000}
                  value={proposal}
                  onChange={(event) => setProposal(event.target.value)}
                />
              </label>
            )
          )}
          <p>
            {retiring
              ? "保留原文和关联任务，退出当前检索范围。请检查引用该需求的资料。"
              : invitation
                ? "本地模拟支持 1 至 48 小时。"
                : "本地规则检查 [REQ-001] 引用及部分时限、额度、登录和发布权限冲突，仍需人工核对。"}
            审批通过后生效。
          </p>
          <button
            type="button"
            className="primary"
            disabled={busy || (retiring && !reason.trim())}
            onClick={async () => {
              const result = await run(() =>
                retiring
                  ? request<{ analysisId: string }>(
                      `/requirements/${id}/analyses`,
                      {
                        expectedVersion: original.version,
                        retireReason: reason.trim(),
                      },
                    )
                  : proposeChange(
                      id,
                      original.version,
                      draft ? original.description : proposal,
                    ),
              );
              if (result) router.push(`${base}/analyses/${result.analysisId}`);
            }}
          >
            {busy ? "处理中…" : retiring ? "提交废弃提案" : "提交分析"}
          </button>
        </>
      )}
    </>
  );
}
