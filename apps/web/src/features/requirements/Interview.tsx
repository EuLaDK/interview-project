import { useRef, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import {
  type Answers,
  type Discussion,
  type Field,
  guideInterview,
  listDiscussions,
  loadInterview,
  saveInterview,
  steps,
  switchDiscussion,
} from "./interview/api";
import Discussions from "./interview/Discussions";
import PublishPreview from "./interview/PublishPreview";

export default function Interview() {
  const { base } = useProject();
  const dialog = useRef<HTMLDialogElement>(null);
  const [data, setData] = useState<Answers>();
  const [guidance, setGuidance] =
    useState<Awaited<ReturnType<typeof guideInterview>>>();
  const [discussions, setDiscussions] = useState<Discussion[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const guide = guidance?.guide;
  const field = guide?.field;
  const previous =
    field && field !== "preview" ? steps[steps.indexOf(field) - 1] : undefined;
  const hasContent =
    data &&
    (data.preview ||
      data.notes.trim() ||
      steps.some((key) => data[key].trim()));

  async function perform(action: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (error) {
      setError((error as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function show(answers: Answers, step?: Field) {
    const result = await guideInterview(answers, step);
    setData(
      result.guide.field === "preview"
        ? { ...answers, preview: result.guide.preview }
        : answers,
    );
    setGuidance(result);
  }
  function open() {
    dialog.current?.showModal();
    perform(async () => {
      const [answers, items] = await Promise.all([
        loadInterview(),
        listDiscussions(),
      ]);
      setDiscussions(items);
      await show(answers);
    });
  }
  function save(answers: Answers, pause: boolean) {
    perform(async () => {
      const saved = await saveInterview(answers);
      if (pause) {
        dialog.current?.close();
        return;
      }
      await show(saved);
    });
  }
  function move(id?: number) {
    if (!data) return;
    perform(async () => {
      const saved = hasContent ? await saveInterview(data) : data;
      // 保留第一次保存后得到的版本号，切换失败时仍可继续修改刚保存的内容。
      setData(saved);
      const next = await switchDiscussion(saved.version, id);
      setGuidance(undefined);
      setDiscussions([]);
      await show(next);
      setDiscussions(await listDiscussions());
    });
  }
  return (
    <>
      <button type="button" className="push" onClick={open}>
        需求访谈
      </button>
      <dialog
        ref={dialog}
        aria-label="需求访谈"
        onCancel={(event) => {
          if (busy) event.preventDefault();
        }}
        onClose={() => {
          setData(undefined);
          setGuidance(undefined);
          setDiscussions([]);
        }}
      >
        <div className="row">
          <h2>需求访谈</h2>
          <button
            type="button"
            className="push"
            disabled={busy}
            onClick={() => dialog.current?.close()}
          >
            关闭
          </button>
        </div>
        {error && <p role="alert">{error}</p>}
        {busy && <p role="status">处理中…</p>}
        {data && guide && (
          <fieldset
            disabled={busy}
            style={{ border: 0, padding: 0, minWidth: 0 }}
          >
            <small>
              仅自己可见 ·{" "}
              {guidance.offline
                ? "暂时无法生成建议，已切换为手动填写"
                : "本机模拟"}
            </small>
            <Discussions items={discussions} resume={move} />
            {guide.field !== "preview" ? (
              <>
                <h3>{guide.question}</h3>
                <p>{guide.hint}</p>
                <textarea
                  aria-label={guide.question}
                  maxLength={guide.field === "goal" ? 160 : 12000}
                  value={data[guide.field]}
                  onChange={(event) => {
                    // 回答变化后使旧建议失效，防止把上一版答案发布到项目。
                    const updated = {
                      ...data,
                      [guide.field]: event.target.value,
                    };
                    delete updated.preview;
                    setData(updated);
                  }}
                />
                <label>
                  私人备注（不会发给 AI 或带入发布预览）
                  <textarea
                    maxLength={12000}
                    value={data.notes}
                    onChange={(event) =>
                      setData({ ...data, notes: event.target.value })
                    }
                  />
                </label>
                <div className="filters">
                  {previous && (
                    <button
                      type="button"
                      onClick={() => perform(() => show(data, previous))}
                    >
                      上一步
                    </button>
                  )}
                  <button
                    type="button"
                    className="primary"
                    disabled={!data[guide.field].trim()}
                    onClick={() => save(data, false)}
                  >
                    {guide.field === "test" ? "核对公开内容" : "下一步"}
                  </button>
                </div>
              </>
            ) : (
              data.preview && (
                <PublishPreview
                  key={data.version}
                  preview={data.preview}
                  change={(preview) => setData({ ...data, preview })}
                  back={() => perform(() => show(data, "test"))}
                  publish={() =>
                    perform(async () => {
                      const card = await request<{ id: string }>(
                        "/interview/publish",
                        {
                          ...data.preview,
                          version: data.version,
                          confirmed: true,
                        },
                      );
                      window.location.assign(`${base}/requirements/${card.id}`);
                    })
                  }
                />
              )
            )}
            <div className="filters">
              <button
                type="button"
                disabled={!hasContent}
                onClick={() => save(data, true)}
              >
                保存并暂停
              </button>
              <button
                type="button"
                disabled={!hasContent}
                onClick={() => move()}
              >
                保留为讨论并新建
              </button>
            </div>
          </fieldset>
        )}
      </dialog>
    </>
  );
}
