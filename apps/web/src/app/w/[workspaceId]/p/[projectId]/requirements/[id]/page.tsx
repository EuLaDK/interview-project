import RequirementEditor from "@/features/requirements/RequirementEditor";

export default async function Page({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <RequirementEditor key={id} id={id} />;
}
