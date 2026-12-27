import { request } from "@/lib/api/client";

export const steps = ["goal", "rule", "test"] as const;
export type Field = (typeof steps)[number];
export type Preview = {
  title: string;
  description: string;
  criterion: string;
  decision: string;
};
export type Answers = Record<Field, string> & {
  version: number;
  notes: string;
  preview?: Preview;
};
export type Discussion = { id: number; goal: string; savedAt: string };
type Question = { field: Field; question: string; hint: string };
type Guide = Question | { field: "preview"; preview: Preview };

const manual: Record<Field, Question> = {
  goal: {
    field: "goal",
    question: "谁想完成什么事？",
    hint: "用一句话概括角色和目标。",
  },
  rule: {
    field: "rule",
    question: "需要遵守什么规则？",
    hint: "写清适用条件、限制和例外。",
  },
  test: {
    field: "test",
    question: "怎样证明功能符合预期？",
    hint: "给出可以复现的操作和结果。",
  },
};

export const loadInterview = () => request<Answers>("/interview");
export const saveInterview = (answers: Answers) =>
  request<Answers>("/interview", answers, "PUT");
export const listDiscussions = () =>
  request<Discussion[]>("/interview/discussions");
export const switchDiscussion = (version: number, id?: number) =>
  request<Answers>(`/interview/discussions${id ? `/${id}/resume` : ""}`, {
    version,
  });

export async function guideInterview(
  answers: Answers,
  step?: Field,
): Promise<{ guide: Guide; offline: boolean }> {
  const { goal, rule, test, preview } = answers;
  if (!step && preview)
    return { guide: { field: "preview", preview }, offline: false };
  // 回看上一题只向引导接口传递该题之前的上下文，原有答案仍保留在编辑区。
  const context = {
    goal: step === "goal" ? "" : goal,
    rule: step === "goal" || step === "rule" ? "" : rule,
    test: step ? "" : test,
  };
  try {
    return {
      guide: await request<Guide>("/interview/guide", context),
      offline: false,
    };
  } catch {
    const missing = steps.find((key) => !context[key].trim());
    return {
      guide: missing
        ? manual[missing]
        : {
            field: "preview",
            preview: {
              title: goal,
              description: rule,
              criterion: test,
              decision: "",
            },
          },
      offline: true,
    };
  }
}
