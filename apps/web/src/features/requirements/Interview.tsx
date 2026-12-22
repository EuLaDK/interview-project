import { useRef, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";

const questions = [
  [
    "goal",
    "谁想完成什么事？",
    "用一句话概括，例如「项目管理员批量邀请成员」。",
  ],
  [
    "rule",
    "需要遵守什么规则？",
    "写清适用条件和例外，例如每次最多邀请 20 人。",
  ],
  [
    "test",
    "怎样证明功能符合预期？",
    "给出一个可以复现的操作和结果，例如提交 21 人时提示超限。",
  ],
] as const;
type Answers = {
  version: number;
  goal: string;
  rule: string;
  test: string;
  notes: string;
};
const fields = [
  ["title", "需求标题"],
  ["description", "需求描述"],
  ["criterion", "验收标准"],
  ["decision", "决策摘要与理由"],
] as const;

export default function Interview() {
  const { base } = useProject();
  const dialog = useRef<HTMLDialogElement>(null);
  const [data, setData] = useState<Answers>();
  const [step, setStep] = useState(0);
  const [preview, setPreview] = useState({
    title: "",
    description: "",
    criterion: "",
    decision: "",
  });
  const [confirmed, setConfirmed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const question = questions[step];
  async function perform(action: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  function open() {
    dialog.current?.showModal();
    setData(undefined);
    setConfirmed(false);
    perform(async () => {
      const saved = await request<Answers>("/interview");
      setData(saved);
      const next = questions.findIndex(([key]) => !saved[key].trim());
      setStep(next < 0 ? 2 : next);
    });
  }
  function save(answers: Answers, pause: boolean) {
    perform(async () => {
      const saved = await request<Answers>("/interview", answers, "PUT");
      setData(saved);
      if (pause) {
        dialog.current?.close();
        return;
      }
      if (step === 2) {
        setPreview({
          title: saved.goal,
          description: saved.rule,
          criterion: saved.test,
          decision: "",
        });
        setConfirmed(false);
      }
      setStep(step + 1);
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
        onCancel={(e) => {
          if (busy) e.preventDefault();
        }}
        onClose={() => setData(undefined)}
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
        {data && (
          <fieldset
            disabled={busy}
            style={{ border: 0, padding: 0, minWidth: 0 }}
          >
            {question ? (
              <>
                <small>仅自己可见 · 本地引导 {step + 1} / 3</small>
                <h3>{question[1]}</h3>
                <p>{question[2]}</p>
                <textarea
                  aria-label={question[1]}
                  maxLength={step === 0 ? 160 : 12000}
                  value={data[question[0]]}
                  onChange={(e) =>
                    setData({ ...data, [question[0]]: e.target.value })
                  }
                />
                <label>
                  私人备注（不会带入发布预览）
                  <textarea
                    maxLength={12000}
                    value={data.notes}
                    onChange={(e) =>
                      setData({ ...data, notes: e.target.value })
                    }
                  />
                </label>
                <div className="row">
                  {step > 0 && (
                    <button type="button" onClick={() => setStep(step - 1)}>
                      上一步
                    </button>
                  )}
                  <button type="button" onClick={() => save(data, true)}>
                    保存并暂停
                  </button>
                  <button
                    type="button"
                    className="primary"
                    disabled={!data[question[0]].trim()}
                    onClick={() => save(data, false)}
                  >
                    {step === 2 ? "核对公开内容" : "下一步"}
                  </button>
                </div>
              </>
            ) : (
              <>
                <h3>核对公开内容</h3>
                <p>
                  以下四项将对项目成员可见。请删去敏感信息。发布后清空本次私人访谈，需求仍需送审。
                </p>
                {fields.map(([key, label]) => (
                  <label key={key}>
                    {label}
                    <textarea
                      maxLength={key === "title" ? 160 : 12000}
                      value={preview[key]}
                      onChange={(e) => {
                        setConfirmed(false);
                        setPreview({ ...preview, [key]: e.target.value });
                      }}
                    />
                  </label>
                ))}
                <label>
                  <input
                    type="checkbox"
                    checked={confirmed}
                    onChange={(e) => setConfirmed(e.target.checked)}
                  />{" "}
                  同意向项目成员公开以上内容
                </label>
                <div className="row">
                  <button type="button" onClick={() => setStep(2)}>
                    返回访谈
                  </button>
                  <button
                    type="button"
                    className="primary"
                    disabled={
                      !confirmed ||
                      Object.values(preview).some((v) => !v.trim())
                    }
                    onClick={() =>
                      perform(async () => {
                        const card = await request<{ id: string }>(
                          "/interview/publish",
                          { ...preview, version: data.version, confirmed },
                        );
                        window.location.assign(
                          base + "/requirements/" + card.id,
                        );
                      })
                    }
                  >
                    发布决策并创建草稿
                  </button>
                </div>
              </>
            )}
          </fieldset>
        )}
      </dialog>
    </>
  );
}
