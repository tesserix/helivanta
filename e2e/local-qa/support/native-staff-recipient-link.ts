const localOrigin = "http://helivanta.localhost:4301";

export function nativeStaffRecipientLink(
  text: unknown,
  expectedInvitation?: string,
): string | undefined {
  if (typeof text !== "string" || text.length > 65_536) return undefined;
  if (
    expectedInvitation !== undefined &&
    !/^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(
      expectedInvitation,
    )
  )
    return undefined;
  for (const match of text.matchAll(/https?:\/\/[^\s<>"']+/g)) {
    let link: URL;
    try {
      link = new URL(match[0]);
    } catch {
      continue;
    }
    if (
      (link.origin !== localOrigin && link.origin !== "https://helivanta.app") ||
      link.username ||
      link.password ||
      link.pathname !== "/staff/accept" ||
      link.search ||
      !link.hash
    )
      continue;
    if (
      expectedInvitation !== undefined &&
      new URLSearchParams(link.hash.slice(1)).get("invitation")?.toLowerCase() !==
        expectedInvitation.toLowerCase()
    )
      continue;
    // The owner's fixed production mail origin routes to this isolated harness UI.
    return `${localOrigin}${link.pathname}${link.hash}`;
  }
  return undefined;
}
