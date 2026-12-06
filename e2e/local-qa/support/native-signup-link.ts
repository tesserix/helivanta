export function nativeSignupLink(
  text: unknown,
  phase: "email" | "password",
  owner?: string,
): string | undefined {
  if (typeof text !== "string" || text.length > 65_536 || (phase === "password" && !owner)) return;
  if (owner && !/^[A-Za-z0-9_-]{1,200}$/.test(owner)) return;
  const accepted = new Set<string>();
  const links = text.match(/https?:\/\/[^\s<>]+/g) ?? [];
  if (links.length > 32) return;
  for (const link of links) {
    try {
      const url = new URL(link);
      if (
        url.origin !== "http://helivanta.localhost:4301" ||
        url.username ||
        url.password ||
        url.pathname !== "/signup/verify" ||
        url.search ||
        url.hash.length > 1024
      )
        continue;
      const fields = new URLSearchParams(url.hash.slice(1));
      if (
        [...fields.keys()].length !== 3 ||
        !["phase", "userId", "code"].every((key) => fields.getAll(key).length === 1)
      )
        continue;
      const subject = fields.get("userId");
      const code = fields.get("code");
      if (
        fields.get("phase") !== phase ||
        !subject ||
        !/^[A-Za-z0-9_-]{1,200}$/.test(subject) ||
        (owner && subject !== owner) ||
        !code ||
        code.length > 20
      )
        continue;
      accepted.add(link);
    } catch {
      // A malformed unrelated URL must not replace the local delivery outcome.
    }
  }
  return accepted.size === 1 ? accepted.values().next().value : undefined;
}
