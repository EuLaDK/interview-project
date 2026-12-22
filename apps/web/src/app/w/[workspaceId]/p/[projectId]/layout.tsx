import { notFound } from "next/navigation";
import ProjectLayout from "@/components/layout/ProjectLayout";

export default async function Layout({
  children,
  params,
}: {
  children: React.ReactNode;
  params: Promise<{ workspaceId: string; projectId: string }>;
}) {
  const { workspaceId, projectId } = await params;
  if (!/^W-[1-9]\d*$/.test(workspaceId) || !/^P-[1-9]\d*$/.test(projectId))
    notFound();
  const base = `/w/${workspaceId}/p/${projectId}`;
  return (
    <ProjectLayout key={base} base={base}>
      {children}
    </ProjectLayout>
  );
}
