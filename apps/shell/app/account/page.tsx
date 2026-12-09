import { redirect } from "next/navigation";
import { accountOnlyMode } from "@/lib/account-mode";
import { AccountPanel } from "@/components/account/panel";

export default function AccountPage() {
  if (!accountOnlyMode()) redirect("/");
  return (
    <>
      <h1 className="sr-only">Helivanta account</h1>
      <AccountPanel />
    </>
  );
}
