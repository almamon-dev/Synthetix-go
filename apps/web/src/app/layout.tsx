import type { Metadata } from "next";
import { AppProvider } from "@/shared/providers/app-provider";
import "./globals.css";

export const metadata: Metadata = {
  title: "Synthetix ERP — Multi-Tenant SaaS",
  description: "Modular Monolith Go + Next.js + PostgreSQL RLS Multi-Tenant ERP",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body className="min-h-screen antialiased">
        <AppProvider>{children}</AppProvider>
      </body>
    </html>
  );
}

