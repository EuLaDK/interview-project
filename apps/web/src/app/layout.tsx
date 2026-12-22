import "@/app/globals.css";

export const metadata = { title: "循迹 · TracePlan" };

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="zh-CN">
      <body>{children}</body>
    </html>
  );
}
