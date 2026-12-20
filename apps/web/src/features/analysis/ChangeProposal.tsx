import { useState } from 'react'
import { useRouter } from 'next/navigation'
import { base, useProject } from '@/components/layout/ProjectLayout'
import { proposeChange } from './api'

export default function ChangeProposal({initial}: {initial: string}) {
  const { project, busy, run } = useProject()
  const original = project.requirements['REQ-008']
  const [proposal, setProposal] = useState(initial)
  const router = useRouter()
  if (!original) return <p>未找到邀请链接需求。</p>
  return <>
    <small>REQ-008 · v{original.version}</small><h2>{original.title}</h2>
    当前生效<p>{original.description}</p>
    {project.role !== 'Viewer' && <>
      <label>变更提案<textarea value={proposal} onChange={event => setProposal(event.target.value)}/></label>
      <p>本地模拟支持 1 至 48 小时。审批前，正式需求保持不变。</p>
      <button className="primary" disabled={busy} onClick={async () => {
        const result = await run(() => proposeChange(original.version,proposal))
        if (result) router.push(`${base}/analyses/${result.analysisId}`)
      }}>{busy ? '处理中…' : '提交分析'}</button>
    </>}
  </>
}
