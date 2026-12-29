import type { Card } from "@/features/requirements/types";

export type Report = {
  attempts?: number;
  retryAt?: string;
  pauseReason?: "BUDGET" | "POLICY" | "BILLING" | "RETRY_LIMIT";
  triggeredBy?: string;
  batchId?: string;
  groupId?: string;
  prerequisites?: string[];
  submittedBy?: string;
  submittedAt?: string;
  previousReport?: string;
  reusedSources: number;
  checkedSources: number;
  baseVersion: number;
  knowledgeRevision: number;
  checkedRevision?: number;
  revalidations?: {
    at: string;
    by: string;
    from: number;
    to: number;
    checked: number;
    reused: number;
    version: number;
  }[];
  requirementId: string;
  id: string;
  version: number;
  status:
    | "QUEUED"
    | "RUNNING"
    | "PAUSED"
    | "FAILED"
    | "WAITING"
    | "READY"
    | "APPLIED"
    | "STALE"
    | "REJECTED";
  returnedAt?: string;
  returnedBy?: string;
  returnReason?: string;
  error?: string;
  proposedDescription: string;
  retireReason?: string;
  reviewer?: string;
  assignments?: { by: string; to: string; at: string }[];
  approvedAt?: string;
  approvedBy?: string;
  findings: {
    sourceId: string;
    sourceVersion: number;
    kind: string;
    quote: string;
    reason: string;
    questionId?: string;
    decision?: string;
    reviewer?: string;
  }[];
  groups: {
    id: string;
    status: string;
    blockedBy: string[];
    version: number;
    changes: {
      resourceId: string;
      baseVersion: number;
      before: string;
      after: string;
    }[];
  }[];
};

export type Task = {
  issueUrl?: string;
  issueState?: "open" | "closed" | "";
  iteration: string;
  targetRelease: string;
  dependsOn: number[];
  planned: boolean;
  id: number;
  title: string;
  code: string;
  sourceVersion: number;
  priority: string;
  dueDate: string;
  assignee: string;
  status: string;
  version: number;
};

export type ProjectDocument = {
  formatVersion?: number;
  content?: import("@tiptap/react").JSONContent;
  visibility: "PROJECT" | "MANAGERS" | "PRIVATE" | "SELECTED";
  readers: string[];
  manage: boolean;
  id: number;
  title: string;
  body: string;
  version: number;
};

export type Project = {
  internal: boolean;
  teamMember: boolean;
  inherited: boolean;
  visibilityVersion: number;
  name: string;
  workspace: string;
  workspaceName: string;
  documents: ProjectDocument[];
  email: string;
  role: "Owner" | "Admin" | "Member" | "Viewer";
  requirements: Record<string, Card>;
  reports: Report[];
  history: Card[];
  tasks: Task[];
  members: string[];
  decisionCodes: string[];
};
