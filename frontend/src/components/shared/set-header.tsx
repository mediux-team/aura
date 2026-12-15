import { setRefsToFormItems } from "@/helper/download-modal/set-to-form-item";
import { formatDateAndTime, formatLastUpdatedDate } from "@/helper/format-date-last-updates";
import { makePlural } from "@/helper/make_plural";
import { mediuxSetURL, useMediuxSiteLink } from "@/helper/mediux-links";
import { CalendarDays, Download, ExternalLink, Tag, User } from "lucide-react";

import { useMemo, useState } from "react";
import { Link } from "react-router";

import { AssetImage, SingleItemSet } from "@/components/shared/asset-image";
import { isInServer } from "@/components/shared/carousel-display";
import { DimmedBackground } from "@/components/shared/dimmed_backdrop";
import { DotList } from "@/components/shared/dot-list";
import DownloadModal from "@/components/shared/download-modal";
import { FavoriteRankBadge } from "@/components/shared/favorite-rank-badge";
import { SEASON_IMAGE_TYPES, setImageCounts } from "@/components/shared/set-images";
import { formatNumber } from "@/components/statistics/format";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { H1 } from "@/components/ui/typography";

import { cn } from "@/lib/cn";
import { resizedImage } from "@/lib/image-sizes";
import { mediuxImageURL } from "@/lib/mediux-image-url";
import { useUserPreferencesStore } from "@/lib/stores/global-user-preferences";

import { useImageTheme } from "@/hooks/use-image-theme";

import type { BaseSetInfo, ImageFile, IncludedItem, SetRef } from "@/types/media-and-posters/sets";

type IncludedItems = { [tmdb_id: string]: IncludedItem };

// What kind of set it is
const SET_TYPE_NAMES: Record<string, string> = {
  show: "Show Set",
  movie: "Movie Set",
  collection: "Collection Set",
  boxset: "Box Set",
};

// MediUX's empty date
const NO_DATE = "0001-01-01T00:00:00Z";

// pickImage is the set's image of the first type it has, from an item in your library when it can be
function pickImage(sets: SetRef[], includedItems: IncludedItems, types: string[]): ImageFile | undefined {
  const images = sets.flatMap((set) => set.images ?? []);
  const inLibrary = (image: ImageFile) => {
    const found = isInServer(includedItems, image.item_tmdb_id);
    return Boolean(found && typeof found !== "boolean");
  };
  for (const type of types) {
    const ofType = images.filter((image) => image.type === type);
    const picked = ofType.find(inLibrary) ?? ofType[0];
    if (picked) return picked;
  }
  return undefined;
}

// A date that's a time ago, with the exact date on hover
function AgoDate({ label, date }: { label: string; date: string }) {
  if (!date || date === NO_DATE) return null;
  const ago = formatLastUpdatedDate(date, date);
  return (
    <span title={formatDateAndTime(date)}>
      {label} {ago.charAt(0).toLowerCase() + ago.slice(1)}
    </span>
  );
}

// SetHeader is a set's backdrop, poster, title, creator, dates, counts and actions, like an item's page
export function SetHeader({
  baseSetInfo,
  posterSets,
  includedItems = {},
}: {
  baseSetInfo: BaseSetInfo;
  posterSets: SetRef[];
  includedItems?: IncludedItems;
}) {
  const mediuxSiteLink = useMediuxSiteLink();
  const mediuxURL =
    baseSetInfo.id && baseSetInfo.type ? mediuxSetURL(mediuxSiteLink, baseSetInfo.type, baseSetInfo.id) : "";
  const showDateModified = useUserPreferencesStore((state) => state.showDateModified);
  const setShowDateModified = useUserPreferencesStore((state) => state.setShowDateModified);
  const showImageName = useUserPreferencesStore((state) => state.showImageName);
  const setShowImageName = useUserPreferencesStore((state) => state.setShowImageName);

  const poster = useMemo(
    () => pickImage(posterSets, includedItems, ["collection_poster", "poster", "season_poster"]),
    [posterSets, includedItems]
  );
  // The set's backdrop, else the backdrop MediUX has for one of its items
  const backdropURL = useMemo(() => {
    const backdrop = pickImage(posterSets, includedItems, ["collection_backdrop", "backdrop", "season_backdrop"]);
    if (backdrop) return mediuxImageURL(backdrop, "optimized");
    const itemIDs = new Set(posterSets.flatMap((set) => (set.images ?? []).map((image) => image.item_tmdb_id)));
    for (const tmdbID of itemIDs) {
      const url = includedItems[tmdbID]?.mediux_info?.backdrop_url;
      if (url) return url;
    }
    return "";
  }, [posterSets, includedItems]);

  // The page takes its colours from the poster, else the backdrop, else MediUX's accent for the poster's item, like an item's page
  const themeImages = useMemo(() => {
    const urls = [];
    if (poster) {
      const libraryTitle = includedItems[poster.item_tmdb_id]?.media_item?.library_title;
      urls.push(resizedImage(mediuxImageURL(poster, undefined, libraryTitle), 640));
    }
    // Only aura's own images, as MediUX's can't be read for their colours
    if (backdropURL.startsWith("/api/")) urls.push(backdropURL);
    return urls;
  }, [poster, backdropURL, includedItems]);
  useImageTheme(themeImages, poster ? includedItems[poster.item_tmdb_id]?.mediux_info?.accent_color : undefined);

  // The set's logo, shown in place of the title once it loads
  const logo = useMemo(
    () => pickImage(posterSets, includedItems, ["collection_logo", "logo"]),
    [posterSets, includedItems]
  );
  const logoURL = logo ? mediuxImageURL(logo, "optimized") : "";
  const [logoLoadedURL, setLogoLoadedURL] = useState("");
  const [logoFailedURL, setLogoFailedURL] = useState("");

  const counts = setImageCounts(posterSets);
  const title = baseSetInfo.title;

  return (
    <>
      {backdropURL && <DimmedBackground backdropURL={backdropURL} />}

      {/* Room for the backdrop when there is one */}
      <div className={backdropURL ? "pt-24 lg:pt-36" : "pt-4 lg:pt-8"}>
        <span className="mb-2 block text-xs font-medium uppercase tracking-wider text-muted-foreground lg:mb-3">
          {SET_TYPE_NAMES[baseSetInfo.type] ?? "Set"}
        </span>
        <div
          className={cn(
            "grid gap-x-4 gap-y-5 lg:gap-x-9",
            poster
              ? // On desktop the title takes the poster's spare height, so the buttons line up with its bottom
                "grid-cols-[120px_minmax(0,1fr)] sm:grid-cols-[160px_minmax(0,1fr)] lg:grid-cols-[220px_minmax(0,1fr)] lg:grid-rows-[1fr_auto]"
              : "grid-cols-1"
          )}
        >
          {/* Poster */}
          {poster && (
            <div className="self-end lg:row-span-2">
              <SingleItemSet images={posterSets.flatMap((set) => set.images ?? [])}>
                <AssetImage
                  image={poster}
                  imageType="mediux"
                  aspect="poster"
                  className="w-full rounded-xl shadow-2xl shadow-black/50"
                  includedItems={includedItems}
                  priority
                  // Its name and date show with the set's images below, not here
                  captions={false}
                />
              </SingleItemSet>
            </div>
          )}

          {/* Title and details */}
          <div className="flex min-w-0 flex-col gap-2 self-end lg:gap-3">
            {logoURL && logoFailedURL !== logoURL && (
              <img
                key={logoURL}
                src={logoURL}
                alt={title}
                width={800}
                height={400}
                loading="eager"
                className={cn(
                  "h-auto max-h-24 w-auto max-w-full object-contain object-left drop-shadow-lg sm:max-h-28 lg:max-h-24 lg:max-w-sm",
                  logoLoadedURL !== logoURL && "hidden"
                )}
                onLoad={() => setLogoLoadedURL(logoURL)}
                onError={() => setLogoFailedURL(logoURL)}
              />
            )}
            <H1
              className={cn(
                "mb-0 leading-tight",
                title.length > 28 ? "text-xl sm:text-2xl lg:text-5xl" : "text-2xl sm:text-3xl lg:text-6xl",
                logoURL && logoLoadedURL === logoURL && "sr-only"
              )}
            >
              {title}
            </H1>
            <div className="flex flex-col gap-1 text-sm text-muted-foreground sm:flex-row sm:flex-wrap sm:items-center sm:gap-x-2 lg:text-base">
              <Link
                to={`/creator/${baseSetInfo.creator}`}
                className="flex items-center gap-1.5 font-medium text-foreground/90 hover:underline"
              >
                <Avatar className="h-5 w-5 rounded-md">
                  <AvatarImage src={`/api/images/mediux/avatar?username=${baseSetInfo.creator}`} />
                  <AvatarFallback className="rounded-md">
                    <User className="h-3.5 w-3.5" />
                  </AvatarFallback>
                </Avatar>
                {baseSetInfo.creator}
                <FavoriteRankBadge username={baseSetInfo.creator} />
              </Link>
              <p className="flex flex-wrap items-center gap-x-2 gap-y-1">
                <span className="hidden sm:inline" aria-hidden="true">
                  ·
                </span>
                <AgoDate label="Created" date={baseSetInfo.date_created} />
                {baseSetInfo.date_updated && baseSetInfo.date_updated !== NO_DATE && (
                  <>
                    {/* On a phone, Updated starts its own line */}
                    <span className="basis-full sm:hidden" aria-hidden="true" />
                    <span className="hidden sm:inline" aria-hidden="true">
                      ·
                    </span>
                    <AgoDate label="Updated" date={baseSetInfo.date_updated} />
                  </>
                )}
              </p>
              {/* The downloads on their own line */}
              {baseSetInfo.download_count > 0 && (
                <span className="sm:basis-full">
                  {formatNumber(baseSetInfo.download_count)} {makePlural(baseSetInfo.download_count, "download")}
                </span>
              )}
            </div>
          </div>

          {/* Counts and actions, under the poster on a phone */}
          <div className={cn("flex min-w-0 flex-col gap-4", poster && "col-span-2 lg:col-span-1 lg:col-start-2")}>
            {counts.length > 0 && (
              <DotList
                items={counts.map((count) => ({ key: count.type, label: count.label }))}
                dot="·"
                // On a phone the season images start their own line
                phoneBreakBefore={counts.findIndex((count) => SEASON_IMAGE_TYPES.includes(count.type))}
                className="text-sm text-[var(--primary-dynamic)]"
                dotClassName="text-muted-foreground"
              />
            )}
            <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
              <DownloadModal
                baseSetInfo={baseSetInfo}
                formItems={setRefsToFormItems(posterSets, includedItems)}
                trigger={
                  <Button className="h-10 gap-2 bg-[var(--primary-dynamic)] px-4 font-semibold text-primary-foreground hover:bg-[var(--primary-dynamic)]/90 cursor-pointer max-sm:flex-1">
                    <Download className="h-4 w-4" />
                    Download
                  </Button>
                }
              />
              {mediuxURL && (
                <Button asChild variant="outline" className="h-10 gap-2 px-4 max-sm:flex-1">
                  <a href={mediuxURL} target="_blank" rel="noopener noreferrer">
                    <ExternalLink className="h-4 w-4" />
                    View on MediUX
                  </a>
                </Button>
              )}
              <label className="flex cursor-pointer items-center gap-2 text-sm text-muted-foreground max-sm:w-full sm:ml-auto">
                <CalendarDays className="h-4 w-4" />
                Show Modified Date
                <Switch checked={showDateModified} onCheckedChange={setShowDateModified} />
              </label>
              <label className="flex cursor-pointer items-center gap-2 text-sm text-muted-foreground max-sm:w-full">
                <Tag className="h-4 w-4" />
                Show Image Name
                <Switch checked={showImageName} onCheckedChange={setShowImageName} />
              </label>
            </div>
          </div>
        </div>
      </div>
    </>
  );
}
