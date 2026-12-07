"use client";

import Link from "next/link";
import { capabilityForPage, usePermissions, useReleaseCapabilities } from "@helivanta/api";

export function WardIndentLink({
  hospital,
  room,
  bed,
}: {
  hospital: string;
  room: string;
  bed: string;
}) {
  const release = useReleaseCapabilities();
  const { can } = usePermissions();
  if (
    !release.available(capabilityForPage("/pharmacy/ward-indent-requests")) ||
    !can("pharmacy.indent.read")
  )
    return null;
  return (
    <Link
      className="text-sm underline"
      href={`/pharmacy/ward-indent-requests?${new URLSearchParams({ hospital, room, bed })}`}
    >
      Request ward medicines
    </Link>
  );
}
