import { request } from '@/lib/api/client'
import type { Report } from '@/types/api'

export function proposeChange(expectedVersion: number, proposedDescription: string) {
  return request<{analysisId: string}>('/requirements/REQ-008/analyses', {expectedVersion,proposedDescription})
}

export function answerQuestion(report: Report) {
  return request(`/analyses/${report.id}/answers`, {
    expectedVersion: report.version, questionId: 'Q-018', answer: '每次重发时都生成新链接。',
  })
}
