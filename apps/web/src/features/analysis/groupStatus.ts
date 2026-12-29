import type { Report } from "@/types/api";

export function pendingGroups(report: Report, reports: Report[]) {
  return (
    report.prerequisites?.filter(
      (id) =>
        !reports.some(
          (item) =>
            item.batchId === report.batchId &&
            item.groupId === id &&
            item.status === "APPLIED",
        ),
    ) ?? []
  );
}

export function waitingForGroup(report: Report, reports: Report[]) {
  return report.status === "READY" && pendingGroups(report, reports).length > 0;
}
