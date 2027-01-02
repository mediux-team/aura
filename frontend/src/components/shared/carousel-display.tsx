import React from "react";

import { AssetImage, SingleItemSet } from "@/components/shared/asset-image";
import { CarouselItem } from "@/components/ui/carousel";

import { useDownloadDefaults, useUserPreferencesStore } from "@/lib/stores/global-user-preferences";

import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";
import type { ImageFile, IncludedItem, SetRef } from "@/types/media-and-posters/sets";
import type { TYPE_DOWNLOAD_DEFAULT_TYPE_OPTIONS } from "@/types/ui-options";

// LogoAndSquareArt is a title's square art over its logo, in the column after its poster and backdrop.
// Beside a poster, the square art keeps the poster's height, so the logo lines up with the backdrop.
// thumbs are shown under the square art in the logo's place, when the title has no logo.
export function LogoAndSquareArt({
  logos,
  squareArt,
  thumbs = [],
  besidePoster,
  className,
  includedItems,
  matchedToItem,
}: {
  logos: ImageFile[];
  squareArt: ImageFile[];
  thumbs?: ImageFile[];
  besidePoster: boolean;
  className: string;
  includedItems?: { [tmdb_id: string]: IncludedItem };
  matchedToItem?: boolean;
}) {
  if (logos.length === 0 && squareArt.length === 0) return null;
  // The poster's height is only kept when there's something under the square art to line up
  const keepPosterHeight = besidePoster && (logos.length > 0 || thumbs.length > 0);
  const squares = squareArt.map((img) => (
    <AssetImage
      key={img.id}
      image={img}
      imageType="mediux"
      aspect="square"
      className={className}
      includedItems={includedItems}
      matchedToItem={matchedToItem}
    />
  ));
  return (
    <CarouselItem>
      <div className="space-y-2">
        {keepPosterHeight ? <div className="aspect-[2/3] space-y-2">{squares}</div> : squares}
        {logos.map((img) => (
          <AssetImage
            key={img.id}
            image={img}
            imageType="mediux"
            aspect="logo"
            className={className}
            includedItems={includedItems}
            matchedToItem={matchedToItem}
          />
        ))}
        {thumbs.map((img) => (
          <AssetImage
            key={img.id}
            image={img}
            imageType="mediux"
            aspect="thumb"
            className={className}
            includedItems={includedItems}
            matchedToItem={matchedToItem}
          />
        ))}
      </div>
    </CarouselItem>
  );
}

export function CarouselDisplay({
  sets,
  includedItems = {},
  dimNotFound = false,
  currentTmdbId,
  libraryTitle,
}: {
  sets: SetRef[];
  includedItems?: { [tmdb_id: string]: IncludedItem };
  dimNotFound?: boolean;
  currentTmdbId?: string; // The item the page is for, shown first after the collection's own images
  libraryTitle?: string; // The item's library, for its Download Defaults
}) {
  const { types: downloadDefaultTypes } = useDownloadDefaults(libraryTitle);
  const showOnlyDownloadDefaults = useUserPreferencesStore((state) => state.showOnlyDownloadDefaults);

  function shouldShow(type: TYPE_DOWNLOAD_DEFAULT_TYPE_OPTIONS) {
    return !showOnlyDownloadDefaults || downloadDefaultTypes.includes(type);
  }

  return (
    <>
      {sets.map((set) => {
        if (!set.images || set.images.length === 0) return null;

        return (
          <SingleItemSet key={set.id} images={set.images}>
            {/* The collection's own images, first */}
            {(() => {
              const collectionPosters = shouldShow("collection_poster")
                ? set.images.filter((img) => img.type === "collection_poster")
                : [];
              const collectionBackdrops = shouldShow("collection_backdrop")
                ? set.images.filter((img) => img.type === "collection_backdrop")
                : [];
              const collectionLogos = shouldShow("collection_logo")
                ? set.images.filter((img) => img.type === "collection_logo")
                : [];
              const collectionSquareArt = shouldShow("collection_square_art")
                ? set.images.filter((img) => img.type === "collection_square_art")
                : [];
              // set.collection is only set when the collection is on the media server
              const collectionClassName = `w-full ${!set.collection && dimNotFound ? "opacity-35" : ""}`;
              return (
                <>
                  {(collectionPosters.length > 0 || collectionBackdrops.length > 0) && (
                    <CarouselItem key={`${set.id}-collection`}>
                      <div className="space-y-2">
                        {collectionPosters.map((img) => (
                          <AssetImage
                            key={img.id}
                            image={img}
                            imageType="mediux"
                            aspect="poster"
                            className={collectionClassName}
                          />
                        ))}
                        {collectionBackdrops.map((img) => (
                          <AssetImage
                            key={img.id}
                            image={img}
                            imageType="mediux"
                            aspect="backdrop"
                            className={collectionClassName}
                          />
                        ))}
                      </div>
                    </CarouselItem>
                  )}
                  <LogoAndSquareArt
                    key={`${set.id}-collection-logo`}
                    logos={collectionLogos}
                    squareArt={collectionSquareArt}
                    besidePoster={collectionPosters.length > 0}
                    className={collectionClassName}
                  />
                </>
              );
            })()}

            {/* Posters and Backdrops grouped by item_tmdb_id */}
            {(() => {
              // Unique tmdbIds for posters/backdrops
              const uniqueTmdbIds = [
                ...new Set(
                  set.images
                    .filter(
                      (img) =>
                        ["poster", "backdrop", "thumb", "logo", "square_art"].includes(img.type) &&
                        (shouldShow("poster") ||
                          shouldShow("backdrop") ||
                          shouldShow("thumb") ||
                          shouldShow("logo") ||
                          shouldShow("square_art")) &&
                        typeof img.item_tmdb_id === "string" &&
                        img.item_tmdb_id.trim() !== ""
                    )
                    .map((img) => img.item_tmdb_id as string)
                ),
              ];

              // Sort: the item the page is for, then available-first (only when dimNotFound=true),
              // then by release date (newest first)
              const sortedTmdbIds = uniqueTmdbIds.sort((a, b) => {
                if (currentTmdbId && (a === currentTmdbId) !== (b === currentTmdbId)) {
                  return a === currentTmdbId ? -1 : 1;
                }
                if (dimNotFound) {
                  const aAvail =
                    isInServer(includedItems, a) && typeof isInServer(includedItems, a) !== "boolean" ? 1 : 0;
                  const bAvail =
                    isInServer(includedItems, b) && typeof isInServer(includedItems, b) !== "boolean" ? 1 : 0;
                  if (aAvail !== bAvail) return bAvail - aAvail;
                }

                return getReleaseEpoch(includedItems, b) - getReleaseEpoch(includedItems, a);
              });

              return sortedTmdbIds.map((tmdbId) => {
                const posters = set.images.filter((img) => img.type === "poster" && img.item_tmdb_id === tmdbId);
                const backdrops = set.images.filter((img) => img.type === "backdrop" && img.item_tmdb_id === tmdbId);
                const thumbs = shouldShow("thumb")
                  ? set.images.filter((img) => img.type === "thumb" && img.item_tmdb_id === tmdbId)
                  : [];
                const logos = shouldShow("logo")
                  ? set.images.filter((img) => img.type === "logo" && img.item_tmdb_id === tmdbId)
                  : [];
                const squareArt = shouldShow("square_art")
                  ? set.images.filter((img) => img.type === "square_art" && img.item_tmdb_id === tmdbId)
                  : [];

                const available = isInServer(includedItems, tmdbId);
                const isAvailable = available && typeof available !== "boolean";
                // Without a logo, the thumb goes under the square art, beside the backdrop
                const thumbsBesideBackdrop =
                  logos.length === 0 && squareArt.length > 0 && shouldShow("backdrop") && backdrops.length > 0;
                const logoAndSquareArt = (
                  <LogoAndSquareArt
                    key={`${set.id}-logo-${tmdbId}`}
                    logos={logos}
                    squareArt={squareArt}
                    thumbs={thumbsBesideBackdrop ? thumbs : []}
                    besidePoster={shouldShow("poster") && posters.length > 0}
                    className={`w-full ${!isAvailable && dimNotFound ? "opacity-35" : ""}`}
                    includedItems={includedItems}
                    matchedToItem={isAvailable}
                  />
                );

                if (posters.length === 0 && backdrops.length === 0 && thumbs.length === 0) return logoAndSquareArt;

                return (
                  <React.Fragment key={`${set.id}-media-${tmdbId}`}>
                    <CarouselItem>
                      <div className="space-y-2">
                        {shouldShow("poster") &&
                          posters.map((img) => (
                            <AssetImage
                              key={img.id}
                              image={img}
                              imageType="mediux"
                              aspect="poster"
                              className={`w-full ${!isAvailable && dimNotFound ? "opacity-35" : ""}`}
                              includedItems={includedItems}
                              matchedToItem={isAvailable}
                            />
                          ))}
                        {shouldShow("backdrop") &&
                          backdrops.map((img) => (
                            <AssetImage
                              key={img.id}
                              image={img}
                              imageType="mediux"
                              aspect="backdrop"
                              className={`w-full ${!isAvailable && dimNotFound ? "opacity-35" : ""}`}
                              includedItems={includedItems}
                              matchedToItem={isAvailable}
                            />
                          ))}
                        {(thumbsBesideBackdrop ? [] : thumbs).map((img) => (
                          <AssetImage
                            key={img.id}
                            image={img}
                            imageType="mediux"
                            aspect="thumb"
                            className={`w-full ${!isAvailable && dimNotFound ? "opacity-35" : ""}`}
                            includedItems={includedItems}
                            matchedToItem={isAvailable}
                          />
                        ))}
                      </div>
                    </CarouselItem>
                    {logoAndSquareArt}
                  </React.Fragment>
                );
              });
            })()}

            {/* Season Posters and Backdrops with Latest Titlecards */}
            {(() => {
              // One column per season with a poster or a backdrop, specials are season 0
              const seasonPosterCandidates = (set.images ?? []).filter((img) => {
                if (img.type !== "season_poster" && img.type !== "season_backdrop") return false;
                if (!shouldShow("season_poster") && !shouldShow("season_backdrop")) return false;
                return typeof img.item_tmdb_id === "string" && img.item_tmdb_id.trim() !== "";
              });

              if (seasonPosterCandidates.length === 0) return null;

              // Deduplicate: keep one image per (tmdbId, season_number), the poster when there is one
              const bestByKey = new Map<string, (typeof set.images)[number]>();
              for (const img of seasonPosterCandidates) {
                const tmdbId = String(img.item_tmdb_id);
                const seasonNum = img.season_number ?? 0;
                const key = `${tmdbId}:${seasonNum}`;

                const prev = bestByKey.get(key);
                if (!prev || (prev.type === "season_backdrop" && img.type === "season_poster")) {
                  bestByKey.set(key, img);
                  continue;
                }
                if (prev.type !== img.type) continue;

                const prevT = new Date(prev.modified ?? 0).getTime();
                const nextT = new Date(img.modified ?? 0).getTime();
                if (nextT > prevT) bestByKey.set(key, img);
              }

              const seasonPosters = Array.from(bestByKey.values()).sort((a, b) => {
                const aTmdb = typeof a.item_tmdb_id === "string" ? a.item_tmdb_id : "";
                const bTmdb = typeof b.item_tmdb_id === "string" ? b.item_tmdb_id : "";

                const aSeason = a.season_number ?? 0;
                const bSeason = b.season_number ?? 0;

                if (dimNotFound) {
                  const aAvail = aTmdb ? (hasSeason(includedItems, aTmdb, aSeason) ? 1 : 0) : 0;
                  const bAvail = bTmdb ? (hasSeason(includedItems, bTmdb, bSeason) ? 1 : 0) : 0;
                  if (aAvail !== bAvail) return bAvail - aAvail;
                }

                // keep shows with newer release dates first (tie-breaker across multiple tmdbIds)
                const rel = getReleaseEpoch(includedItems, bTmdb) - getReleaseEpoch(includedItems, aTmdb);
                if (rel !== 0) return rel;

                // season high -> low (Specials=0 naturally fall to the end)
                if (aSeason !== bSeason) return bSeason - aSeason;

                // newest modified first
                return new Date(b.modified ?? 0).getTime() - new Date(a.modified ?? 0).getTime();
              });

              return seasonPosters.map((seasonPoster) => {
                const tmdbId = seasonPoster.item_tmdb_id as string;
                const seasonNum = seasonPoster.season_number ?? 0;

                const seasonImage = (type: "season_poster" | "season_backdrop") =>
                  shouldShow(type)
                    ? (set.images ?? []).find(
                        (img) =>
                          img.type === type && img.item_tmdb_id === tmdbId && (img.season_number ?? 0) === seasonNum
                      )
                    : undefined;
                const poster = seasonImage("season_poster");
                const backdrop = seasonImage("season_backdrop");

                // Find the latest titlecard for THIS tmdbId + season
                const matchingTitlecards = (set.images ?? []).filter(
                  (img) => img.type === "titlecard" && img.item_tmdb_id === tmdbId && img.season_number === seasonNum
                );

                const latestTitlecard =
                  matchingTitlecards.length > 0
                    ? matchingTitlecards.slice().sort((a, b) => (b.episode_number ?? 0) - (a.episode_number ?? 0))[0]
                    : null;

                return (
                  <CarouselItem key={`${set.id}-season-${seasonPoster.id}`}>
                    <div className="space-y-2">
                      {[poster, backdrop].map(
                        (image) =>
                          image && (
                            <AssetImage
                              key={image.id}
                              image={image}
                              imageType="mediux"
                              aspect={image.type === "season_poster" ? "poster" : "backdrop"}
                              className={`w-full ${
                                !hasSeason(includedItems, tmdbId, seasonNum) && dimNotFound ? "opacity-35" : ""
                              }`}
                              includedItems={includedItems}
                              matchedToItem={hasSeason(includedItems, tmdbId, seasonNum)}
                            />
                          )
                      )}

                      {shouldShow("titlecard") && latestTitlecard && (
                        <AssetImage
                          image={latestTitlecard}
                          imageType="mediux"
                          aspect="titlecard"
                          className={`w-full ${
                            !hasSeason(includedItems, tmdbId, seasonNum) && dimNotFound ? "opacity-35" : ""
                          }`}
                          includedItems={includedItems}
                          matchedToItem={hasSeason(includedItems, tmdbId, seasonNum)}
                        />
                      )}
                    </div>
                  </CarouselItem>
                );
              });
            })()}

            {/* Standalone Titlecards (only if no season posters exist) */}
            {!set.images.some((img) => img.type === "season_poster" || img.type === "season_backdrop") &&
              shouldShow("titlecard") && (
                <>
                  {Object.entries(
                    set.images
                      .filter((img) => img.type === "titlecard" && img.season_number != null)
                      .reduce(
                        (acc, img) => {
                          const season = img.season_number!;
                          if (!acc[season]) acc[season] = [];
                          acc[season].push(img);
                          return acc;
                        },
                        {} as Record<number, typeof set.images>
                      )
                  )
                    .sort(([aSeason, aCards], [bSeason, bCards]) => {
                      const aSeasonNum = Number(aSeason);
                      const bSeasonNum = Number(bSeason);

                      if (dimNotFound) {
                        const aFirst = aCards[0];
                        const bFirst = bCards[0];

                        const aTmdbId = typeof aFirst?.item_tmdb_id === "string" ? aFirst.item_tmdb_id : "";
                        const bTmdbId = typeof bFirst?.item_tmdb_id === "string" ? bFirst.item_tmdb_id : "";

                        const aAvail = aTmdbId ? (hasSeason(includedItems, aTmdbId, aSeasonNum) ? 1 : 0) : 0;
                        const bAvail = bTmdbId ? (hasSeason(includedItems, bTmdbId, bSeasonNum) ? 1 : 0) : 0;

                        if (aAvail !== bAvail) return bAvail - aAvail; // available first
                      }

                      return bSeasonNum - aSeasonNum; // high -> low
                    })
                    .map(([season, cards]) =>
                      (cards as typeof set.images)
                        .sort((a, b) => {
                          // Prioritize available episodes if dimNotFound is enabled
                          if (dimNotFound) {
                            const aAvail = hasEpisode(
                              includedItems,
                              a.item_tmdb_id as string,
                              a.season_number || 0,
                              a.episode_number
                            )
                              ? 1
                              : 0;
                            const bAvail = hasEpisode(
                              includedItems,
                              b.item_tmdb_id as string,
                              b.season_number || 0,
                              b.episode_number
                            )
                              ? 1
                              : 0;
                            if (aAvail !== bAvail) return bAvail - aAvail; // available first
                          }
                          // Newest modified first
                          return new Date(b.modified).getTime() - new Date(a.modified).getTime();
                        })
                        .slice(0, 3)
                        .map((card) => (
                          <CarouselItem key={`${set.id}-titlecard-${season}-${card.id}`}>
                            <div className="space-y-2">
                              <AssetImage
                                image={card}
                                imageType="mediux"
                                aspect="titlecard"
                                className={`w-full ${!hasEpisode(includedItems, card.item_tmdb_id as string, card.season_number || 0, card.episode_number) && dimNotFound ? "opacity-35" : ""}`}
                                includedItems={includedItems}
                                matchedToItem={hasEpisode(
                                  includedItems,
                                  card.item_tmdb_id as string,
                                  card.season_number || 0,
                                  card.episode_number
                                )}
                              />
                            </div>
                          </CarouselItem>
                        ))
                    )}
                </>
              )}
          </SingleItemSet>
        );
      })}
    </>
  );
}

// Look at the included items to see if the Media Item is filled out for that tmdb id
export function isInServer(includedItems: { [tmdb_id: string]: IncludedItem }, tmdbId: string): MediaItem | boolean {
  const includedItem = includedItems ? includedItems[tmdbId] : undefined;
  if (!includedItem) return false;
  if (!includedItem.media_item) return false;
  if (
    includedItem.media_item &&
    includedItem.media_item.library_title !== "" &&
    includedItem.media_item.rating_key !== ""
  )
    return includedItem.media_item;
  return false;
}

export function hasSeason(
  includedItems: { [tmdb_id: string]: IncludedItem },
  tmdbId: string,
  season_number: number
): boolean {
  const inServer = isInServer(includedItems, tmdbId);
  if (!inServer || typeof inServer === "boolean") return false;
  const mediaItem = inServer as MediaItem;
  if (!mediaItem.series) return false;
  const season = mediaItem.series.seasons?.find((s) => s.season_number === season_number);
  return season !== undefined;
}

export function hasEpisode(
  includedItems: { [tmdb_id: string]: IncludedItem },
  tmdbId: string,
  season_number: number,
  episode_number?: number
): boolean {
  const inServer = isInServer(includedItems, tmdbId);
  if (!inServer || typeof inServer === "boolean") {
    return false;
  }
  const mediaItem = inServer as MediaItem;
  if (!mediaItem.series) {
    return false;
  }
  const season = mediaItem.series.seasons?.find((s) => s.season_number === season_number);
  if (!season) {
    return false;
  }
  if (episode_number == null) {
    return false;
  }
  const episode = season.episodes?.find((e) => e.episode_number === episode_number);
  if (!episode) {
    return false;
  }
  return true;
}

type MediuxInfoDateFields = {
  release_date?: string | null;
  first_air_date?: string | null;
  air_date?: string | null;
  date?: string | null;
};

export function getReleaseEpoch(includedItems: { [tmdb_id: string]: IncludedItem }, tmdbId: string): number {
  const ii = includedItems?.[tmdbId] as (IncludedItem & { mediux_info?: MediuxInfoDateFields }) | undefined;
  const info = ii?.mediux_info;

  const raw = info?.release_date ?? info?.first_air_date ?? info?.air_date ?? info?.date ?? null;

  if (typeof raw !== "string" || raw.trim() === "") return 0;

  const t = Date.parse(raw);
  return Number.isFinite(t) ? t : 0;
}
