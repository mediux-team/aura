import { ReturnErrorMessage } from "@/services/api-error-return";
import { GetMediaItemDetails } from "@/services/mediaserver/get-media-item-details";
import { GetSetByID } from "@/services/mediux/get-set-by-id";

import { useEffect, useState } from "react";
import { useParams, useSearchParams } from "react-router";

import { ErrorMessage } from "@/components/shared/error-message";
import Loader from "@/components/shared/loader";
import { SetCardSkeletons } from "@/components/shared/page-skeletons";
import { SetHeader } from "@/components/shared/set-header";
import { SetImages } from "@/components/shared/set-images";

import { useMediaStore } from "@/lib/stores/global-store-media-store";
import { usePosterSetsStore } from "@/lib/stores/global-store-poster-sets";

import { useTabName } from "@/hooks/use-tab-title";

import type { APIResponse } from "@/types/api/api-response";
import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";
import type { BaseSetInfo, IncludedItem, SetRef } from "@/types/media-and-posters/sets";
import type { TYPE_DB_SET_TYPE_OPTIONS } from "@/types/ui-options";

// The set types the set page can get from MediUX
const SET_TYPES: string[] = ["show", "movie", "collection"];

interface ShownSet {
  baseInfo: BaseSetInfo;
  posterSets: SetRef[];
  includedItems: { [tmdb_id: string]: IncludedItem };
}

const SetPageContent = () => {
  const params = useParams<{ "set-id": string }>();
  const [searchParams] = useSearchParams();
  const setID = decodeURIComponent(params["set-id"] ?? "");

  const stored = usePosterSetsStore();
  const storedMediaItem = useMediaStore((state) => state.mediaItem);
  const storedIsThisSet = stored.hasHydrated && stored.setBaseInfo.id === setID;

  // What the link says about the set, or the stored set and item when it doesn't say
  const setType = searchParams.get("type") ?? (storedIsThisSet ? stored.setBaseInfo.type : "");
  const libraryTitle = searchParams.get("library") ?? (storedIsThisSet ? (storedMediaItem?.library_title ?? "") : "");
  const tmdbID = searchParams.get("tmdb_id") ?? (storedIsThisSet ? (storedMediaItem?.tmdb_id ?? "") : "");
  const edition = searchParams.get("edition") ?? (storedIsThisSet ? (storedMediaItem?.edition ?? "") : "");

  const [latest, setLatest] = useState<ShownSet | null>(null);
  const [error, setError] = useState<APIResponse<unknown> | null>(null);
  const [loading, setLoading] = useState(true);

  // The set is always loaded from MediUX, as the stored set can be old
  useEffect(() => {
    if (!stored.hasHydrated) return;
    let cancelled = false;
    setLatest(null);
    setError(null);
    setLoading(true);

    // A box set isn't one set, it's shown as it was stored
    if (setType && !SET_TYPES.includes(setType)) {
      setLoading(false);
      return;
    }
    if (!libraryTitle) {
      setError(
        ReturnErrorMessage("This link doesn't say which library the set is for, open the set from a media item")
      );
      setLoading(false);
      return;
    }

    void (async () => {
      const response = await GetSetByID(libraryTitle, tmdbID, setID, setType as TYPE_DB_SET_TYPE_OPTIONS, edition);
      if (cancelled) return;
      if (response.status === "error" || !response.data?.set?.id) {
        setError(response);
      } else {
        const set = response.data.set;
        setLatest({
          baseInfo: {
            id: set.id,
            title: set.title,
            type: set.type,
            creator: set.creator,
            date_created: set.date_created,
            date_updated: set.date_updated,
            download_count: set.download_count,
          },
          posterSets: [set],
          includedItems: response.data.included_items ?? {},
        });
      }
      setLoading(false);
    })();

    return () => {
      cancelled = true;
    };
  }, [stored.hasHydrated, setID, setType, libraryTitle, tmdbID, edition]);

  // A show's seasons and episodes, to know which of them are in your library
  const [seriesByID, setSeriesByID] = useState<{ [tmdb_id: string]: MediaItem["series"] }>({});
  useEffect(() => {
    if (!latest) return;
    const shows = Object.entries(latest.includedItems).filter(
      ([, item]) => item.media_item?.type === "show" && item.media_item.rating_key && !item.media_item.series
    );
    if (shows.length === 0) return;
    let cancelled = false;
    void Promise.all(
      shows.map(async ([tmdbID, { media_item }]) => {
        const details = await GetMediaItemDetails(
          media_item.title,
          media_item.rating_key,
          media_item.library_title,
          "item"
        );
        return [tmdbID, details.data?.media_item?.series] as const;
      })
    ).then((found) => {
      if (!cancelled) setSeriesByID(Object.fromEntries(found.filter(([, series]) => series)));
    });
    return () => {
      cancelled = true;
    };
  }, [latest]);

  // The stored set shows while the latest loads, when it's this set
  const shown: ShownSet | null =
    latest ??
    (storedIsThisSet
      ? { baseInfo: stored.setBaseInfo, posterSets: stored.posterSets || [], includedItems: stored.includedItems }
      : null);
  useTabName(shown?.baseInfo.title);

  if (!shown) {
    if (error) {
      return (
        <div className="flex flex-col items-center p-6 gap-4">
          <ErrorMessage error={error} />
        </div>
      );
    }
    if (loading) {
      return (
        <div className="p-4 pb-10 lg:p-6">
          <SetCardSkeletons count={1} message="Loading the set..." />
        </div>
      );
    }
    return <Loader className="mt-10" message="Set not found" />;
  }

  // The included items with their seasons and episodes, once they've loaded
  const includedItems = Object.fromEntries(
    Object.entries(shown.includedItems).map(([tmdbID, item]) =>
      seriesByID[tmdbID]
        ? [tmdbID, { ...item, media_item: { ...item.media_item, series: seriesByID[tmdbID] } }]
        : [tmdbID, item]
    )
  );

  if (shown.posterSets.length === 0) {
    return (
      <div className="flex flex-col items-center p-6 gap-4">
        <ErrorMessage error={ReturnErrorMessage("This set has no images")} />
      </div>
    );
  }

  return (
    <div className="p-4 pb-10 lg:p-6">
      <SetHeader baseSetInfo={shown.baseInfo} posterSets={shown.posterSets} includedItems={includedItems} />
      {shown.posterSets.map((set, index) => (
        // Closer to the header than to the set before
        <div key={set.id} className={index === 0 ? "mt-6" : "mt-10"}>
          <SetImages set={set} includedItems={includedItems} dimNotFound={true} />
        </div>
      ))}
    </div>
  );
};

export default SetPageContent;
