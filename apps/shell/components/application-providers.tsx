"use client";

import type { ReactNode } from "react";
import { usePathname } from "next/navigation";
import { AppProviders } from "@helivanta/api";
import { isPublicPath } from "@/lib/session-routes";

export function ApplicationProviders({
  children,
  accountOnly = false,
}: {
  children: ReactNode;
  accountOnly?: boolean;
}) {
  const pathname = usePathname();
  return (
    <AppProviders redirectOnSessionChange={!accountOnly && !isPublicPath(pathname)}>
      {children}
    </AppProviders>
  );
}
