import ImpactReport from "@/features/analysis/ImpactReport";

export default async function Page({
  params,
}: {
  params: Promise<{ analysisId: string }>;
}) {
  const { analysisId } = await params;
  return <ImpactReport key={analysisId} analysisId={analysisId} />;
}
