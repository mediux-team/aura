import { Badge } from "@/components/ui/badge";

export function MediuxSignedOutBadge({ showName = false }: { showName?: boolean }) {
  return (
    <Badge className="border-yellow-400/30 bg-yellow-400/15 px-1.5 text-[11px] text-yellow-300">
      {showName ? "MediUX signed out" : "Signed out"}
    </Badge>
  );
}
