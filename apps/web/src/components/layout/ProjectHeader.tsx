import { Box, Search } from 'lucide-react'
import AssistantPanel from '@/features/chat/AssistantPanel'
import Link from 'next/link'
import { base } from './ProjectLayout'

export default function ProjectHeader() {
  return <header><Box size={17}/> TracePlan Web
    <Link className="push" href={base+'/requirements'}><Search size={16}/> 搜索需求</Link>
    <AssistantPanel/>
  </header>
}
