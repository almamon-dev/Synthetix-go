import { redirect } from "next/navigation";

export default function LegacyAdminRedirectPage() {
  redirect("/super-admin/dashboard");
}
