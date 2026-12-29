import Link from "next/link";
import { useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import type { Card } from "@/features/requirements/types";
import { request } from "@/lib/api/client";
import {
  type AcceptanceEvent,
  evidenceLabels,
  outcomes,
  result,
  summarize,
} from "./acceptance";
import PullFiles from "./PullFiles";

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
  const groups = summarize(events);
  const missingEvidence =
    kind === "PASS" &&
    !groups.some((group) =>
      group.entries.some(
        (entry) =>
          entry.kind !== "CI" &&
          (!entry.outcome || entry.outcome === "SUCCESS"),
      ),
    );
  const evidence = !["RETURN", "PASS"].includes(kind);
  return (
    <article id={`criterion-${index}`}>
      <div className="row">
        <b>第 {index + 1} 项</b>
        <small className="push">{status}</small>
      </div>
      <p>{card.acceptanceCriteria[index]}</p>
      {groups.length > 0 && (
        <section>
          <b>本轮证据 · {groups.filter((g) => g.url).length} 个 PR</b>
          {groups.map((group) => (
            <div key={group.url}>
              {group.url ? (
                <a href={group.url} target="_blank" rel="noreferrer">
                  {group.url
                    .replace("https://github.com/", "")
                    .replace("/pull/", " #")}
                </a>
              ) : (
                <small>未关联 PR</small>
              )}
              {project.role === "Owner" && group.url && (
                <PullFiles url={group.url} />
              )}
              <p>
                {group.entries
                  .map(
                    (entry) =>
                      (entry.checkKey
                        ? entry.note
                        : evidenceLabels[entry.kind]) +
                      (entry.outcome ? " · " + outcomes[entry.outcome] : ""),
                  )
                  .join(" / ")}
              </p>
            </div>
          ))}
        </section>
      )}
      {events.map((item) => (
        <div
          key={item.id}
          id={`evidence-${item.id}`}
          tabIndex={-1}
          className="evidence-entry"
        >
          <b>{evidenceLabels[item.kind]}</b> · {item.author} ·{" "}
          {new Date(item.createdAt).toLocaleString()}
          {item.outcome && ` · ${outcomes[item.outcome]}`}
          {item.checkKey && <small> · 签名检查</small>}
          {item.pullUrl && (
            <a href={item.pullUrl} target="_blank" rel="noreferrer">
              {" "}
              查看 PR #{item.pullUrl.split("/").at(-1)}
            </a>
          )}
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
            const form = event.currentTarget;
            const fields = new FormData(form);
            const createTask = fields.has("createTask");
            const saved = await run(() =>
              request(`/requirements/${card.id}/acceptance`, {
                version: card.version,
                criterion: index,
                lastId: events[0]?.id || 0,
                kind,
                note,
                createTask,
                pullUrl: fields.get("pullUrl") || "",
                outcome: fields.get("outcome") || "",
              }),
            );
            if (saved) {
              setNote("");
              form.reset();
              setKind("TEST");
            }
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
                    key !== "MERGE" &&
                    (project.role === "Owner" ||
                      !["PASS", "RETURN"].includes(key)),
                )
                .map(([key, label]) => (
                  <option key={key} value={key}>
                    {label}
                  </option>
                ))}
            </select>
          </label>
          {evidence && (
            <label>
              关联 PR（选填）
              <input
                type="url"
                name="pullUrl"
                placeholder="https://github.com/组织/仓库/pull/123"
              />
            </label>
          )}
          {evidence && kind !== "CODE" && (
            <label>
              执行结果
              <select name="outcome" key={kind} defaultValue="UNKNOWN">
                {Object.entries(outcomes)
                  .filter(([key]) => key)
                  .map(([key, label]) => (
                    <option key={key} value={key}>
                      {label}
                    </option>
                  ))}
              </select>
            </label>
          )}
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
          {missingEvidence && (
            <p role="alert">
              本轮缺少可供验收的证据。请补充代码依据、测试或人工验证。仅有 CI
              成功不能证明业务标准已覆盖。
            </p>
          )}
          <button
            type="submit"
            disabled={busy || missingEvidence}
            className="primary"
          >
            保存记录
          </button>
        </form>
      )}
    </article>
  );
}
