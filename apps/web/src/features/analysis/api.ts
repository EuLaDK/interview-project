import { request } from "@/lib/api/client";
import type { Report } from "@/types/api";

export function proposeChange(
  id: string,
  expectedVersion: number,
  proposedDescription: string,
) {
  return request<{ analysisId: string }>(`/requirements/${id}/analyses`, {
    expectedVersion,
    proposedDescription,
  });
}

export function answerQuestion(
  report: Report,
  questionId: string,
  answer: string,
) {
  return request(`/analyses/${report.id}/answers`, {
    expectedVersion: report.version,
    questionId,
    answer,
  });
}
