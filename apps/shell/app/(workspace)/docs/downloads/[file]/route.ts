import { documentationDownload } from "@/lib/documentation-download";

export const dynamic = "force-dynamic";
export async function GET(_request: Request, { params }: { params: Promise<{ file: string }> }) {
  return documentationDownload((await params).file);
}
