import { WardIndentRequests } from "@/components/pharmacy/ward-indent-requests";

export default async function WardIndentRequestsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const params = await searchParams;
  const initialBed =
    typeof params.hospital === "string" &&
    typeof params.room === "string" &&
    typeof params.bed === "string" &&
    params.hospital.length <= 36 &&
    params.room.length <= 20 &&
    params.bed.length <= 20
      ? { hospital: params.hospital, room: params.room, bed: params.bed }
      : undefined;
  return <WardIndentRequests initialBed={initialBed} />;
}
