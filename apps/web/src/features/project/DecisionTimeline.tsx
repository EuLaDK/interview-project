'use client'

import Link from 'next/link'
import { base, useProject } from '@/components/layout/ProjectLayout'

export default function DecisionTimeline() {
  const {project} = useProject()
  const records = project.reports.filter(item => item.status === 'APPLIED').reverse()
  return <><h1>决策记录</h1>
    {!records.length && <p>暂无发布记录。待审批提案可在影响分析中查看。</p>}
    {records.map(report => <section key={report.id} id={report.id}>
      <small>已发布 · R-{report.id}</small><h2>{report.proposedDescription}</h2>
      <p>{report.approvedBy} · {report.approvedAt && new Date(report.approvedAt).toLocaleString()}</p>
      <details open><summary>为什么不能重发原链接？</summary>
        <p>{report.findings.find(item => item.sourceId === 'REQ-015')?.reason}</p>
      </details>
      {report.groups[0]?.changes.map(change => <Link key={change.resourceId} href={base+'/requirements/'+change.resourceId}>
        {change.resourceId} · v{change.baseVersion} → v{change.baseVersion+1}
      </Link>)}
      <Link href={base+'/analyses/'+report.id}>查看分析依据 →</Link>
    </section>)}
  </>
}
