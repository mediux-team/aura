import type { CreatorLink } from "@/services/mediux/creator-sets";
import { Link as LinkIcon } from "lucide-react";

import { useState } from "react";

import { cn } from "@/lib/cn";

// The platforms MediUX supports with their own logo, in public/creator-links. A website has none.
const PLATFORM_NAMES: Record<string, string> = {
  bluesky: "Bluesky",
  buymeacoffee: "Buy Me a Coffee",
  discord: "Discord",
  github: "GitHub",
  instagram: "Instagram",
  kofi: "Ko-fi",
  letterboxd: "Letterboxd",
  patreon: "Patreon",
  paypal: "PayPal",
  reddit: "Reddit",
  simkl: "Simkl",
  trakt: "Trakt",
  twitch: "Twitch",
  youtube: "YouTube",
};

// A website shows its address without https:// and www.
const websiteName = (link: CreatorLink) => {
  try {
    return new URL(link.url).host.replace(/^www\./, "") || link.handle;
  } catch {
    return link.handle || link.url;
  }
};

// Only web addresses open, not other kinds of links
const webAddress = (url: string) => (/^https?:\/\//i.test(url) ? url : "");

// The platform's name, or Website for one aura doesn't know
const platformName = (platform: string) => PLATFORM_NAMES[platform] ?? (platform === "website" ? "Website" : platform);

// The platform's logo, or a link icon for a website, a platform without a logo, or a logo that doesn't load
function PlatformLogo({ platform }: { platform: string }) {
  const [failed, setFailed] = useState(false);
  if (!PLATFORM_NAMES[platform] || failed) return <LinkIcon className="h-4 w-4 shrink-0" aria-hidden="true" />;
  return (
    <img
      src={`/creator-links/${platform}.colour.svg`}
      alt=""
      aria-hidden="true"
      className="h-4 w-4 shrink-0 object-contain"
      onError={() => setFailed(true)}
    />
  );
}

// CreatorLinks shows a creator's links from their MediUX profile as logos
export function CreatorLinks({ links, className }: { links: CreatorLink[]; className?: string }) {
  if (links.length === 0) return null;
  return (
    <ul className={cn("flex flex-wrap items-center gap-1.5", className)} aria-label="Creator links">
      {links.map((link) => {
        const href = webAddress(link.url);
        // The name shows on hover, a website by its address and other platforms by the creator's name there
        const name = link.platform === "website" ? websiteName(link) : link.handle || websiteName(link);
        const title = name ? `${platformName(link.platform)}: ${name}` : platformName(link.platform);
        // A light chip, so every brand colour shows, dark ones too
        const badgeClass =
          "inline-flex h-8 w-8 items-center justify-center rounded-full bg-white/90 text-neutral-800 shadow-sm ring-1 ring-black/5";
        return (
          <li key={`${link.platform}-${link.handle}-${link.url}`}>
            {href ? (
              <a
                href={href}
                target="_blank"
                rel="noopener noreferrer"
                title={title}
                aria-label={title}
                className={cn(badgeClass, "transition-transform hover:scale-110 hover:bg-white")}
              >
                <PlatformLogo platform={link.platform} />
              </a>
            ) : (
              <span title={title} aria-label={title} role="img" className={badgeClass}>
                <PlatformLogo platform={link.platform} />
              </span>
            )}
          </li>
        );
      })}
    </ul>
  );
}
