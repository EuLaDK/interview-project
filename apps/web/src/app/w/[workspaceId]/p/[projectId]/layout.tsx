import { notFound } from 'next/navigation'
import ProjectLayout from '@/components/layout/ProjectLayout'

export default async function Layout({children, params}: {
  children: React.ReactNode
  params: Promise<{workspaceId: string, projectId: string}>
}) {
  const { workspaceId, projectId } = await params
  if (workspaceId !== 'W-1' || projectId !== 'P-1') notFound()
  return <ProjectLayout>{children}</ProjectLayout>
}
