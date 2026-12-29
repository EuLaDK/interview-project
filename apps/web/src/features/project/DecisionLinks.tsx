import Link from "next/link";
import { useProject } from "@/components/layout/ProjectLayout";
import type { Card } from "@/features/requirements/types";

export default function DecisionLinks({ card }: { card: Card }) {
  const { base, project } = useProject();
  const approval = project.reports.find(
    (report) =>
      report.status === "APPLIED" &&
      report.groups.some((group) =>
        group.changes.some(
          (change) =>
            change.resourceId === card.id &&
            change.baseVersion + 1 === card.version,
        ),
      ),
  );
  return (
    <>
      {project.decisionCodes?.includes(card.id) && (
        <Link href={`${base}/decisions#interview-${card.id}`}>访谈决策</Link>
      )}
      {approval && (
        <Link href={`${base}/decisions#${approval.id}`}>
          v{card.version} {approval.retireReason ? "废弃依据" : "发布依据"}
        </Link>
      )}
    </>
  );
}
