import { useProject } from '@/components/layout/ProjectLayout'
import type { Report } from '@/types/api'
import { answerQuestion } from './api'

export default function QuestionPanel({report}: {report: Report}) {
  const {run,busy,project} = useProject()
  if (!['Owner','Admin'].includes(project.role)) return <p>等待项目负责人或管理员确认重发规则。</p>
  return <button disabled={busy} className="primary" onClick={() => run(() => answerQuestion(report))}>
    确认每次重发都生成新链接
  </button>
}
