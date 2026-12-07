export async function verifyUiAssets(origin) {
  const response = await fetch(new URL("/", origin), { signal: AbortSignal.timeout(30000) });
  if (!response.ok || !response.headers.get("content-type")?.includes("text/html"))
    throw new Error("UI document unavailable");
  const html = await response.text();
  const styles = [...html.matchAll(/<link\b[^>]*>/g)]
    .map(([tag]) => tag)
    .filter((tag) => /\brel="stylesheet"/.test(tag))
    .map((tag) => tag.match(/\bhref="([^"]+)"/)?.[1]);
  const scripts = [...html.matchAll(/<script\b[^>]*\bsrc="([^"]+)"/g)].map((match) => match[1]);
  if (!styles.length || !scripts.length) throw new Error("UI application assets missing");
  for (const [paths, type] of [
    [styles, "css"],
    [scripts, "javascript"],
  ]) {
    for (const path of new Set(paths)) {
      if (!path?.startsWith("/_next/static/") || path.includes("..") || path.includes("\\"))
        throw new Error("Unexpected UI asset path");
      const asset = await fetch(new URL(path.replaceAll("&amp;", "&"), origin), {
        signal: AbortSignal.timeout(30000),
        redirect: "error",
      });
      if (
        !asset.ok ||
        !asset.headers.get("content-type")?.includes(type) ||
        !(await asset.text()).trim()
      )
        throw new Error(`UI asset unavailable: ${path.split("?")[0]}`);
    }
  }
  return { stylesheets: new Set(styles).size, scripts: new Set(scripts).size };
}
