'use client'

import Link from 'next/link'
import { base, useProject } from '@/components/layout/ProjectLayout'
import GroupReview from '@/features/approvals/GroupReview'
import QuestionPanel from './QuestionPanel'
import ChangeProposal from './ChangeProposal'

const labels = {QUEUED:'等待分析', RUNNING:'分析中', FAILED:'分析失败', WAITING:'待核实', READY:'待审批', APPLIED:'已发布', STALE:'已失效'}

export default function ImpactReport({analysisId}: {analysisId: string}) {
  const {project} = useProject()
  const reports = [...project.reports].reverse()
  const report = reports.find(item => item.id === analysisId)
  return <><h1>影响分析</h1><div className="columns">
    <section>
      <ChangeProposal key={report?.id || 'new'} initial={report?.proposedDescription || '新发邀请链接有效期为 24 小时。'}/>
      {reports.length > 0 && <h2>分析记录</h2>}
      {reports.map(item => <Link key={item.id} href={base+'/analyses/'+item.id} aria-current={report?.id === item.id ? 'page' : undefined}>
        {item.id} · {labels[item.status]}
      </Link>)}
    </section>
    <section>
      {!report ? <h2>{analysisId === 'new' ? '选择分析记录或提交提案' : '未找到报告'}</h2> : <>
        <small>{report.id} · v{report.version} · {labels[report.status]}</small>
        <h2>{report.proposedDescription}</h2>
        {['QUEUED','RUNNING'].includes(report.status) && <p role="status">正在核对影响范围，可以关闭页面，稍后从分析记录继续查看。</p>}
        {report.status === 'FAILED' && <p role="alert">{report.error} 可使用左侧提案重新提交分析。</p>}
        {report.findings.map(item => <article key={item.sourceId}>
          <small className={item.kind}>{item.kind === 'CONFLICT' ? '明确冲突' : item.kind === 'UNCERTAIN' ? '待核实' : '已澄清'}</small>
          <p>{item.reason}</p><details><summary>原文 · {item.sourceId} v{item.sourceVersion}</summary><p>{item.quote}</p>
            <Link href={`${base}/requirements/${item.sourceId}?version=${item.sourceVersion}`}>打开该修订版 →</Link>
          </details>
        </article>)}
        {report.status === 'WAITING' && <QuestionPanel report={report}/>}
        {['READY','APPLIED'].includes(report.status) && <GroupReview report={report}/>}
        {report.status === 'STALE' && <p role="alert">其他变更已生效，此报告不能再发布。请对照左侧当前版本。</p>}
      </>}
    </section>
  </div></>
}
