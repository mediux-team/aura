import { subscribeToAppEvents } from "@/services/events";

import { useEffect, useState } from "react";

export function useMediuxNeedsReconnect(enabled = true) {
  const [needsReconnect, setNeedsReconnect] = useState(false);
  useEffect(() => {
    if (!enabled) return;
    return subscribeToAppEvents("mediux", (event) => setNeedsReconnect(event.needs_reconnect));
  }, [enabled]);
  return enabled && needsReconnect;
}
