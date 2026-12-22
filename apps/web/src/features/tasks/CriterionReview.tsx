import Link from "next/link";
import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import type { Card } from "@/features/requirements/types";
import { request } from "@/lib/api/client";
import { type AcceptanceEvent, evidenceLabels, result } from "./acceptance";

type Props = {
  card: Card;
  index: number;
  events: AcceptanceEvent[];
  historical: boolean;
  reload: () => Promise<void>;
};

export default function CriterionReview({
  card,
  index,
  events,
  historical,
  reload,
}: Props) {
  const { base, project, busy, run } = useProject();
  const [kind, setKind] = useState("TEST");
  const [note, setNote] = useState("");
  const status = result(events);
  return (
    <article>
      <div className="row">
        <b>第 {index + 1} 项</b>
        <small className="push">{status}</small>
      </div>
      <p>{card.acceptanceCriteria[index]}</p>
      {events.map((item) => (
        <div key={item.id}>
          <b>{evidenceLabels[item.kind]}</b> · {item.author} ·{" "}
          {new Date(item.createdAt).toLocaleString()}
          <p>{item.note}</p>
          {!!item.taskId && (
            <Link href={`${base}/tasks#task-${item.taskId}`}>
              查看整改任务 T-{item.taskId}
            </Link>
          )}
        </div>
      ))}
      {!historical && project.role !== "Viewer" && (
        <form
          onSubmit={async (event) => {
            event.preventDefault();
            const createTask = new FormData(event.currentTarget).has(
              "createTask",
            );
            const saved = await run(() =>
              request(`/requirements/${card.id}/acceptance`, {
                version: card.version,
                criterion: index,
                lastId: events[0]?.id || 0,
                kind,
                note,
                createTask,
              }),
            );
            if (saved) setNote("");
            await reload();
          }}
        >
          <label>
            记录类型
            <select
              value={kind}
              onChange={(event) => setKind(event.target.value)}
            >
              {Object.entries(evidenceLabels)
                .filter(
                  ([key]) =>
                    project.role === "Owner" ||
                    !["PASS", "RETURN"].includes(key),
                )
                .map(([key, label]) => (
                  <option key={key} value={key}>
                    {label}
                  </option>
                ))}
            </select>
          </label>
          <label>
            证据或结论
            <textarea
              required
              maxLength={4000}
              value={note}
              onChange={(event) => setNote(event.target.value)}
              placeholder="填写测试步骤和结果、代码位置或验收意见"
            />
          </label>
          {kind === "RETURN" && (
            <label className="row">
              <input type="checkbox" name="createTask" defaultChecked />
              同步创建整改任务
            </label>
          )}
          <button disabled={busy} className="primary">
            保存记录
          </button>
        </form>
      )}
    </article>
  );
}
