import { cn } from "@/lib/cn";

// Each media server's logo
const MEDIA_SERVER_LOGOS: Record<string, string> = {
  Plex: "/plex-logo.svg",
  Emby: "/emby-logo.svg",
  Jellyfin: "/jellyfin-logo.svg",
  Silo: "/silo-logo.svg",
  Tofa: "/tofa-logo.svg",
};

// MediaServerLogo is a media server's logo, none for a type without one
export function MediaServerLogo({ type, className }: { type: string; className?: string }) {
  const src = MEDIA_SERVER_LOGOS[type];
  if (!src) return null;
  return <img src={src} alt="" aria-hidden="true" className={cn("size-4 shrink-0 object-contain", className)} />;
}

// GitHubLogo is GitHub's mark in the text's colour
export function GitHubLogo({ className }: { className?: string }) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        "inline-block size-4 shrink-0 bg-current [mask:url(/creator-links/github.svg)_center/contain_no-repeat]",
        className
      )}
    />
  );
}
