import "server-only";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { createHash } from "node:crypto";
import manifest from "../content/docs/downloads/manifest.json";
import { DOCUMENTATION_HEADERS, documentationRefusal } from "./documentation-session";

export async function documentationDownload(file: string): Promise<Response> {
  const refusal = await documentationRefusal();
  if (refusal) return refusal;
  if (!Object.hasOwn(manifest.files, file)) {
    return Response.json({ error: "not_found" }, { status: 404, headers: DOCUMENTATION_HEADERS });
  }
  const entry = manifest.files[file as keyof typeof manifest.files];
  try {
    const bytes = await readFile(join(process.cwd(), "content/docs/downloads", file));
    if (
      bytes.length !== entry.bytes ||
      createHash("sha256").update(bytes).digest("hex") !== entry.sha256
    ) {
      throw new Error("documentation_artifact_mismatch");
    }
    return new Response(new Uint8Array(bytes), {
      headers: {
        ...DOCUMENTATION_HEADERS,
        "Content-Type": entry.mediaType,
        "Content-Disposition": `attachment; filename="${file}"`,
        "Content-Length": String(bytes.length),
      },
    });
  } catch {
    return Response.json(
      { error: "documentation_unavailable" },
      { status: 503, headers: DOCUMENTATION_HEADERS },
    );
  }
}
