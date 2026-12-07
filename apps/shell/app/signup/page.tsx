import type { Metadata } from "next";

import { SignupForm } from "./signup-form";

export const metadata: Metadata = { title: "Start your workspace | Helivanta" };

// The form owns its card: only its first step is an entry page (#1767 D1, D3).
export default function SignupPage() {
  return <SignupForm />;
}
