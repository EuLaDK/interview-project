import { Sparkles, X } from "lucide-react";
import Link from "next/link";
import { useRef, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { request } from "@/lib/api/client";
import type { Project } from "@/types/api";

const examples = [
  "为什么不能重发原链接？",
  "邀请链接多久过期？",
  "还有哪些任务？",
];

function answer(question: string, project: Project, base: string) {
  const { requirements, tasks, reports } = project;
  const current = requirements["REQ-008"];
  const invitation = reports.filter((item) => item.requirementId === "REQ-008");
  const pending = invitation.findLast((item) =>
    ["WAITING", "READY"].includes(item.status),
  );
  const approved = invitation.findLast((item) => item.status === "APPLIED");
  const report = pending || approved;
  const incomplete = tasks.filter(
    (task) =>
      task.status !== "已完成" &&
      (!question.includes("我的") || task.assignee === project.email),
  );
  if (/任务|进度|待办/.test(question))
    return (
      <>
        <p>还有 {incomplete.length} 项任务未完成。</p>
        {incomplete.map((task) => (
          <p key={task.id}>
            {task.title} · {task.status}
          </p>
        ))}
        <Link href={base + "/tasks"}>查看任务看板 →</Link>
      </>
    );
  if (!base.endsWith("/P-1"))
    return <p>本项目的本地助手目前支持查询任务进度。</p>;
  if (!/邀请|重发|过期|有效|链接|提醒|冲突/.test(question))
    return (
      <p>本地模拟支持邀请有效期、重发规则和任务进度。可以试试上面的问题。</p>
    );
  const resend = report?.findings.find((item) => item.sourceId === "REQ-015");
  return (
    <>
      <p>当前规则为「{current?.description}」</p>
      {pending && (
        <p>待审批或核实的提案为「{pending.proposedDescription}」，尚未生效。</p>
      )}
      {/重发|提醒|冲突/.test(question) && (
        <p>{resend?.reason || requirements["REQ-015"]?.description}</p>
      )}
      <Link href={`${base}/requirements/REQ-008?version=${current?.version}`}>
        REQ-008 · v{current?.version} 当前规则
      </Link>
      {resend && (
        <Link
          href={`${base}/requirements/REQ-015?version=${resend.sourceVersion}`}
        >
          REQ-015 · v{resend.sourceVersion} 重发依据
        </Link>
      )}
      {report && (
        <Link href={base + "/analyses/" + report.id}>
          分析报告 · {report.id}
        </Link>
      )}
      {approved && (
        <Link href={base + "/decisions#" + approved.id}>
          审批记录 · R-{approved.id}
        </Link>
      )}
    </>
  );
}

export default function AssistantPanel() {
  const dialog = useRef<HTMLDialogElement>(null);
  const [question, setQuestion] = useState("");
  const [response, setResponse] = useState<React.ReactNode>();
  const [loading, setLoading] = useState(false);
  const { base, project } = useProject();
  async function ask(text: string) {
    if (!text.trim()) return;
    setQuestion(text);
    setLoading(true);
    setResponse(null);
    try {
      // 每次提问重新核对当前权限和已发布版本，避免引用页面缓存的旧报告。
      setResponse(answer(text, await request<Project>(), base));
    } catch (error) {
      setResponse(<p role="alert">{(error as Error).message}</p>);
    } finally {
      setLoading(false);
    }
  }
  return (
    <>
      <button onClick={() => dialog.current?.showModal()}>
        <Sparkles size={16} />
        AI 助手
      </button>
      <dialog
        ref={dialog}
        aria-labelledby="assistant-title"
        onClick={(event) => {
          if ((event.target as Element).closest("a")) dialog.current?.close();
        }}
      >
        <div className="row">
          <h2 id="assistant-title">循迹助手</h2>
          <button
            className="push"
            aria-label="关闭助手"
            onClick={() => dialog.current?.close()}
          >
            <X size={18} />
          </button>
        </div>
        <p>{project.email} · 本地模拟，仅使用本项目可见记录</p>
        {(base.endsWith("/P-1") ? examples : examples.slice(2)).map((text) => (
          <button disabled={loading} key={text} onClick={() => ask(text)}>
            {text}
          </button>
        ))}
        <form
          onSubmit={(event) => {
            event.preventDefault();
            ask(question);
          }}
        >
          <label>
            向项目提问
            <input
              required
              value={question}
              onChange={(event) => setQuestion(event.target.value)}
            />
          </label>
          <button className="primary" disabled={loading}>
            提问
          </button>
        </form>
        <div aria-live="polite">
          {loading
            ? "正在核对依据…"
            : response && <article>{response}</article>}
        </div>
      </dialog>
    </>
  );
}
