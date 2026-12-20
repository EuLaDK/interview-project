import type { Card } from '@/features/requirements/types'

export type Report = {
  id: string
  version: number
  status: 'QUEUED' | 'RUNNING' | 'FAILED' | 'WAITING' | 'READY' | 'APPLIED' | 'STALE'
  error?: string
  proposedDescription: string
  approvedAt?: string
  approvedBy?: string
  findings: {sourceId: string, sourceVersion: number, kind: string, quote: string, reason: string}[]
  groups: {version: number, changes: {resourceId: string, baseVersion: number, before: string, after: string}[]}[]
}

export type Task = {
  id: number
  title: string
  code: string
  sourceVersion: number
  priority: string
  dueDate: string
  assignee: string
  status: string
  version: number
}

export type ProjectDocument = {id: number, title: string, body: string, version: number}

export type Project = {
  documents: ProjectDocument[]
  email: string
  role: 'Owner' | 'Admin' | 'Member' | 'Viewer'
  requirements: Record<string, Card>
  reports: Report[]
  history: Card[]
  tasks: Task[]
  members: string[]
}
