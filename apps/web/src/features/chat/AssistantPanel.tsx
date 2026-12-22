import { Sparkles, X } from "lucide-react";
import Link from "next/link";
import { useRef, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { type Hit, sourceLink } from "@/features/requirements/KnowledgeSearch";
import { request } from "@/lib/api/client";
import type { Project } from "@/types/api";
import ConversationHistory, { SaveConversation } from "./ConversationHistory";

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
  if (!base.endsWith("/P-1") || !/邀请|重发|过期|有效|链接|提醒/.test(question))
    return null;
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
  const [audience, setAudience] = useState("personal");
  const [addresses, setAddresses] = useState("");
  const turn = useRef(0);
  const [session, setSession] = useState(0);
  const { base, project } = useProject();
  async function ask(text: string) {
    if (!text.trim()) return;
    const current = ++turn.current;
    setQuestion(text);
    setLoading(true);
    setResponse(null);
    try {
      // 每次提问重新核对当前权限和已发布版本，避免引用页面缓存的旧报告。
      let result =
        audience === "personal"
          ? answer(text, await request<Project>(), base)
          : null;
      if (!result) {
        // 没有模型时直接摘录原文。检索相关度不能代表已确认的结论。
        const recipients =
          audience === "selected"
            ? addresses.split(/[,，]/).map((email) => email.trim())
            : [];
        const found = await request<Hit[]>("/search", {
          q: text,
          audience,
          recipients,
        });
        result = found.length ? (
          <>
            <p>
              {audience === "project"
                ? "全体项目成员可见的原文"
                : audience === "selected"
                  ? "指定成员共同可见的原文"
                  : audience === "supplement"
                    ? "私人补充 · 仅你可见"
                    : "当前可见资料中的相关原文"}
            </p>
            {found.slice(0, 3).map((hit) => (
              <div key={hit.code}>
                <Link href={sourceLink(base, hit)}>
                  {hit.code} · v{hit.version} · {hit.title}
                </Link>
                <p>{hit.quote}</p>
              </div>
            ))}
            <SaveConversation
              recipients={recipients}
              question={text}
              audience={audience}
              hits={found.slice(0, 3)}
            />
          </>
        ) : (
          <p>没有找到相关资料，请试试编号或关键词。</p>
        );
      }
      if (current === turn.current) setResponse(result);
    } catch (error) {
      if (current === turn.current)
        setResponse(<p role="alert">{(error as Error).message}</p>);
    } finally {
      setLoading(false);
    }
  }
  return (
    <>
      <button type="button" onClick={() => dialog.current?.showModal()}>
        <Sparkles size={16} />
        AI 助手
      </button>
      <dialog
        ref={dialog}
        onClose={() => {
          turn.current++;
          setSession((n) => n + 1);
          setResponse(null);
          setQuestion("");
          setAudience("personal");
          setAddresses("");
        }}
        aria-labelledby="assistant-title"
        onKeyDown={(event) => {
          if (
            event.key === "Enter" &&
            event.target instanceof HTMLAnchorElement
          )
            dialog.current?.close();
        }}
        onClick={(event) => {
          if ((event.target as Element).closest("a")) dialog.current?.close();
        }}
      >
        <div className="row">
          <h2 id="assistant-title">循迹助手</h2>
          <button
            type="button"
            className="push"
            aria-label="关闭助手"
            onClick={() => dialog.current?.close()}
          >
            <X size={18} />
          </button>
        </div>
        <p>{project.email} · 本地模拟，仅使用本项目可见记录</p>
        <label>
          回答依据
          <select
            value={audience}
            disabled={loading}
            onChange={(e) => {
              setResponse(null);
              setAudience(e.target.value);
            }}
          >
            <option value="personal">我能查看的全部资料</option>
            <option value="project">项目共同可见资料</option>
            <option value="selected">指定成员共同可见资料</option>
            <option value="supplement">私人补充 · 仅受限文档</option>
          </select>
        </label>
        {audience === "selected" && (
          <label>
            成员邮箱（逗号分隔，不含自己）
            <input
              disabled={loading}
              value={addresses}
              onChange={(e) => {
                setResponse(null);
                setAddresses(e.target.value);
              }}
            />
          </label>
        )}
        <small>切换范围会清空上次回答。提问不会自动发送给其他成员。</small>
        <ConversationHistory key={session + audience} audience={audience} />
        {(base.endsWith("/P-1") ? examples : examples.slice(2)).map((text) => (
          <button
            type="button"
            disabled={loading}
            key={text}
            onClick={() => ask(text)}
          >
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
              maxLength={300}
              value={question}
              onChange={(event) => setQuestion(event.target.value)}
            />
          </label>
          <button type="submit" className="primary" disabled={loading}>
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
