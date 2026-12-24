import { useState } from "react";

import { cn } from "@/lib/cn";

// The backdrop from a creator's MediUX profile, behind the right side of their row. Nothing shows when they don't have one.
// It's cropped near the top, like on MediUX, and dimmer at the end, under the row's buttons. The row needs "relative isolate overflow-hidden".
export function CreatorBackdrop({ username, className }: { username: string; className?: string }) {
  const [loaded, setLoaded] = useState(false);
  return (
    <img
      src={`/api/images/mediux/creator-backdrop?username=${encodeURIComponent(username)}`}
      alt=""
      loading="lazy"
      decoding="async"
      draggable={false}
      className={cn(
        "pointer-events-none absolute inset-y-0 right-0 -z-10 h-full w-3/5 max-w-80 mask-l-from-40% mask-l-to-100% mask-r-from-40% mask-r-to-140% object-cover object-[50%_20%] transition-opacity duration-500 motion-reduce:transition-none",
        loaded ? "opacity-50" : "opacity-0",
        className
      )}
      onLoad={() => setLoaded(true)}
    />
  );
}
