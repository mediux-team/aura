import { ReturnErrorMessage } from "@/services/api-error-return";
import { BulkEditMediaItems } from "@/services/database/bulk";
import type { BulkEditItem, MediaItemsBulkAction, MediaItemsBulkResult } from "@/services/database/bulk";
import {
  GetLibraryItems,
  type LibraryItemsQuery,
  type LibraryProgress,
  RefreshLibrary,
  homeLibraryQuery,
  subscribeToLibraryProgress,
} from "@/services/mediaserver/library-items";
import { Bell, BellOff, Eye, EyeClosedIcon, EyeOffIcon } from "lucide-react";
import { toast } from "sonner";

import React, { useEffect, useMemo, useRef, useState } from "react";

import { CustomPagination } from "@/components/shared/custom-pagination";
import { ErrorMessage } from "@/components/shared/error-message";
import { FilterHome } from "@/components/shared/filter-home";
import { LoadTimingBadge } from "@/components/shared/load-timing-badge";
import HomeMediaItemCard, { HOME_CARD_GRID_GAP } from "@/components/shared/media-item-card";
import { HomeMediaItemCardSkeletonGrid } from "@/components/shared/media-item-card-skeleton";
import { RefreshButton } from "@/components/shared/refresh-button";
import { dismissRefreshToast, libraryProgressToast, showRefreshToast } from "@/components/shared/refresh-toast";
import { ResponsiveGrid } from "@/components/shared/responsive-grid";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";

import { cn } from "@/lib/cn";
import { useSearchQueryStore } from "@/lib/stores/global-store-search-query";
import { useTask } from "@/lib/stores/global-store-tasks";
import { useHomePageStore } from "@/lib/stores/page-store-home";

import { useFirstPageOnSearch, usePagedLoad } from "@/hooks/use-paged-load";

import type { LibrarySection, MediaItem } from "@/types/media-and-posters/media-item-and-library";
import type { BackgroundTask } from "@/types/tasks";

// The toast showing a library refresh
const REFRESH_TOAST_ID = "library-refresh";

// The Bulk Edit actions, grouped like the Saved Items ones
const BULK_ACTION_GROUPS: {
  group: string;
  actions: { value: MediaItemsBulkAction; label: string; icon: typeof Bell }[];
}[] = [
  {
    group: "Ignore",
    actions: [
      { value: "ignore_always", label: "Always Ignore", icon: EyeOffIcon },
      { value: "ignore_until_new_set", label: "Ignore Until New Set is Available", icon: EyeClosedIcon },
      { value: "stop_ignoring", label: "Remove Ignore Status", icon: Eye },
    ],
  },
  {
    group: "Notifications",
    actions: [
      { value: "notify_new_sets_on", label: "Notify on New Sets", icon: Bell },
      { value: "notify_new_sets_off", label: "Stop Notifying on New Sets", icon: BellOff },
    ],
  },
];

const keyOf = (item: BulkEditItem) => `${item.library_title}|${item.tmdb_id}|${item.edition}`;

// The Media Items page, filtered, searched, sorted and paged by aura
export default function MediaItemsPage() {
  const { searchQuery } = useSearchQueryStore();
  const {
    filteredLibraries,
    setFilteredLibraries,
    filterInDB,
    setFilterInDB,
    filterIgnored,
    setFilterIgnored,
    hasSetsAvailableFilter,
    setHasSetsAvailableFilter,
    filterWatching,
    setFilterWatching,
    filterWithoutTMDB,
    setFilterWithoutTMDB,
    currentPage,
    setCurrentPage,
    itemsPerPage,
    setItemsPerPage,
    sortOption,
    setSortOption,
    sortOrder,
    setSortOrder,
  } = useHomePageStore();
  const hasHydrated = useHomePageStore((state) => state.hasHydrated);

  const { shown, loading, error, setError, timing, load } = usePagedLoad(
    GetLibraryItems,
    "Could not load the library",
    setCurrentPage
  );
  const data = shown?.data ?? null;
  const [progress, setProgress] = useState<LibraryProgress | null>(null);
  const refreshing = !!progress?.running;

  const query = useMemo<LibraryItemsQuery>(
    () =>
      homeLibraryQuery(
        {
          filteredLibraries,
          filterInDB,
          filterIgnored,
          hasSetsAvailableFilter,
          filterWatching,
          filterWithoutTMDB,
          sortOption,
          sortOrder,
          currentPage,
          itemsPerPage,
        },
        searchQuery
      ),
    [
      filteredLibraries,
      searchQuery,
      filterInDB,
      filterIgnored,
      hasSetsAvailableFilter,
      filterWatching,
      filterWithoutTMDB,
      sortOption,
      sortOrder,
      currentPage,
      itemsPerPage,
    ]
  );

  useEffect(() => {
    if (!hasHydrated) return;
    void load(query);
  }, [hasHydrated, query, load]);

  useFirstPageOnSearch(searchQuery, setCurrentPage);

  // Show the new items when a refresh finishes, including one started somewhere else
  const queryRef = useRef(query);
  queryRef.current = query;
  useEffect(() => {
    let wasRunning = false;
    return subscribeToLibraryProgress((next) => {
      setProgress(next);
      // The toast is shown from here, so a late progress update can't replace it once it's done
      if (next.running) showRefreshToast(REFRESH_TOAST_ID, libraryProgressToast(next));
      if (wasRunning && !next.running) {
        if (next.failed) {
          setError(ReturnErrorMessage<unknown>("Could not load the libraries from the media server, check the logs"));
          showRefreshToast(REFRESH_TOAST_ID, {
            status: "error",
            title: "Could not load libraries",
            detail: "Check the logs",
          });
        } else {
          showRefreshToast(REFRESH_TOAST_ID, {
            status: "success",
            title: "Libraries loaded",
            detail: `${next.libraries.length} of ${next.libraries.length} ${next.libraries.length === 1 ? "library" : "libraries"} loaded`,
          });
        }
        void load(queryRef.current);
      }
      wasRunning = next.running;
    });
  }, [load, setError]);

  // Reload the libraries from the media server, the progress comes from the stream
  const handleRefresh = async () => {
    setError(null);
    const response = await RefreshLibrary();
    if (response.status === "error") {
      setError(response);
      return;
    }
    if (response.data) setProgress(response.data);
  };

  // Bulk Edit picks items to change at once, picks on other pages are kept. Items without a TMDB ID can't be changed.
  const [bulkEditOn, setBulkEditOn] = useState(false);
  const bulkEditMode = bulkEditOn && !filterWithoutTMDB;
  const [selected, setSelected] = useState<Map<string, BulkEditItem>>(new Map());
  const [bulkAction, setBulkAction] = useState<MediaItemsBulkAction | "">("");
  const toggleBulkEdit = () => {
    setSelected(new Map());
    setBulkAction("");
    setBulkEditOn(!bulkEditMode);
  };
  const pageItems: BulkEditItem[] = (data?.items ?? []).map((item) => ({
    tmdb_id: item.tmdb_id,
    library_title: item.library_title,
    edition: item.edition ?? "",
  }));
  const selectItems = (items: BulkEditItem[], on: boolean) =>
    setSelected((prev) => {
      const next = new Map(prev);
      for (const item of items) {
        if (on) next.set(keyOf(item), item);
        else next.delete(keyOf(item));
      }
      return next;
    });

  // The Bulk Edit action running on the server. Once it finishes, the items are loaded again.
  const [bulkTaskID, setBulkTaskID] = useState<string | null>(null);
  const bulkTask = useTask(bulkTaskID) as BackgroundTask<MediaItemsBulkResult> | undefined;
  useEffect(() => {
    if (!bulkTask || bulkTask.running) return;
    if (!bulkTask.cancelled && !bulkTask.error && bulkTask.failed === 0) setSelected(new Map());
    setBulkTaskID(null);
    void load(queryRef.current);
  }, [bulkTask, load]);
  const runBulkAction = async () => {
    if (!bulkAction) return;
    const response = await BulkEditMediaItems(bulkAction, [...selected.values()]);
    if (response.status === "error" || !response.data) {
      toast.error(response.error?.message || "Could not start the Bulk Edit action");
      return;
    }
    setBulkTaskID(response.data.task.id);
  };
  const BulkActionIcon = BULK_ACTION_GROUPS.flatMap((group) => group.actions).find(
    (action) => action.value === bulkAction
  )?.icon;

  // Leaving the page takes the toast away, as it stops being updated
  useEffect(() => () => dismissRefreshToast(REFRESH_TOAST_ID), []);

  // The filter only needs each library's title and type
  const librarySections = useMemo(
    () =>
      (data?.libraries ?? []).map(
        (library) =>
          ({
            id: library.title,
            title: library.title,
            type: library.type,
            total_size: library.count,
            media_items: [],
          }) as LibrarySection
      ),
    [data?.libraries]
  );

  if (error && !data) {
    return <ErrorMessage error={error} />;
  }

  return (
    <div className="flex items-center justify-center">
      <div className="pb-4 px-4 sm:px-10 w-full">
        {error && data && <ErrorMessage error={error} />}

        {/* Filter & Sort Controls (left), Bulk Edit (right) */}
        <div className="mb-4 mt-4 space-y-2">
          <div className="flex w-full items-center justify-between gap-2">
            <FilterHome
              librarySections={librarySections}
              filteredLibraries={filteredLibraries}
              setFilteredLibraries={setFilteredLibraries}
              filterInDB={filterInDB}
              setFilterInDB={setFilterInDB}
              filterIgnored={filterIgnored}
              setFilterIgnored={setFilterIgnored}
              hasSetsAvailableFilter={hasSetsAvailableFilter}
              setHasSetsAvailableFilter={setHasSetsAvailableFilter}
              filterWatching={filterWatching}
              setFilterWatching={setFilterWatching}
              filterWithoutTMDB={filterWithoutTMDB}
              setFilterWithoutTMDB={setFilterWithoutTMDB}
              withoutTMDBCount={data?.without_tmdb_count ?? 0}
              hasUpdatedAt={data?.has_updated_at ?? false}
              hasEpisodeAddedAt={data?.has_episode_added_at ?? false}
              sortOption={sortOption}
              setSortOption={setSortOption}
              sortOrder={sortOrder}
              setSortOrder={setSortOrder}
              setCurrentPage={setCurrentPage}
              itemsPerPage={itemsPerPage}
              setItemsPerPage={setItemsPerPage}
            />
            {/* Bulk Edit, hidden when there's nothing to pick */}
            {!filterWithoutTMDB && (bulkEditMode || pageItems.length > 0) && (
              <Button
                variant={bulkEditMode ? "destructive" : "secondary"}
                onClick={toggleBulkEdit}
                className={cn(
                  "flex cursor-pointer items-center gap-1 text-xs sm:text-sm",
                  bulkEditMode ? "border-red-600" : "border border-1 border-yellow-500 hover:bg-yellow-800"
                )}
              >
                {bulkEditMode ? "Cancel Bulk Edit" : "Bulk Edit"}
              </Button>
            )}
          </div>
          <LoadTimingBadge
            label="Media Items"
            startedAt={timing.startedAt}
            finishedAt={timing.finishedAt}
            urlMatch="/api/mediaserver/library/items"
          />
        </div>

        {bulkEditMode && pageItems.length > 0 && (
          <div className="mb-4 flex items-center">
            <Checkbox
              id="select-all-items"
              className="mr-2"
              checked={pageItems.every((item) => selected.has(keyOf(item)))}
              onCheckedChange={(checked) => selectItems(pageItems, checked === true)}
            />
            <Label htmlFor="select-all-items" className="ml-1">
              Select All on Page
            </Label>
          </div>
        )}

        {!data ? (
          <HomeMediaItemCardSkeletonGrid />
        ) : (
          <>
            {/* Grid of Cards */}
            <ResponsiveGrid
              size="regular"
              className={cn(HOME_CARD_GRID_GAP, loading && "opacity-60 transition-opacity")}
            >
              {data.items.length === 0 ? (
                <div className="col-span-full text-center text-red-500">
                  <ErrorMessage
                    error={ReturnErrorMessage<string>(
                      `No items ${filterWithoutTMDB ? "without a TMDB ID " : ""}found${searchQuery ? ` matching "${searchQuery}"` : ""} in ${
                        filteredLibraries.length > 0 ? filteredLibraries.join(", ") : "any library"
                      }`
                    )}
                  />
                </div>
              ) : (
                data.items.map((item, index) => (
                  <HomeMediaItemCard
                    key={`${item.library_title}-${item.rating_key}`}
                    item={item as MediaItem}
                    priority={index < 6}
                    selected={bulkEditMode && selected.has(keyOf(pageItems[index]))}
                    onSelect={
                      bulkEditMode
                        ? () => selectItems([pageItems[index]], !selected.has(keyOf(pageItems[index])))
                        : undefined
                    }
                  />
                ))
              )}
            </ResponsiveGrid>

            {/* Pagination */}
            <CustomPagination
              currentPage={data.page}
              totalPages={data.total_pages}
              setCurrentPage={setCurrentPage}
              scrollToTop={true}
              filterItemsLength={data.total}
              itemsPerPage={data.per_page}
            />
          </>
        )}

        {/* Refresh Button */}
        <RefreshButton onClick={() => void handleRefresh()} refreshing={refreshing} />

        {/* Bulk Edit: the action for the picked items */}
        {bulkEditMode && (
          <div className="pointer-events-none sticky bottom-4 z-101 mt-2 flex w-full justify-center">
            <div className="pointer-events-auto flex max-w-full items-center gap-2 rounded-full border bg-background/95 px-2 py-1.5 shadow-lg backdrop-blur-md">
              <Badge variant="secondary" className="shrink-0 rounded-full px-2.5 py-1 text-xs font-medium tabular-nums">
                {selected.size} selected
              </Badge>
              <Separator orientation="vertical" className="h-5" />
              <Select value={bulkAction} onValueChange={(value) => setBulkAction(value as MediaItemsBulkAction)}>
                <SelectTrigger className="h-8 w-auto min-w-0 shrink rounded-full border-0 text-xs sm:min-w-[150px] [&>span]:truncate shadow-none focus-visible:ring-1">
                  <SelectValue placeholder="Choose an action" />
                </SelectTrigger>
                <SelectContent className="z-102">
                  {BULK_ACTION_GROUPS.map((group, index) => (
                    <React.Fragment key={group.group}>
                      {index > 0 && <SelectSeparator />}
                      <SelectGroup>
                        <SelectLabel>{group.group}</SelectLabel>
                        {group.actions.map((action) => (
                          <SelectItem key={action.value} value={action.value}>
                            {action.label}
                          </SelectItem>
                        ))}
                      </SelectGroup>
                    </React.Fragment>
                  ))}
                </SelectContent>
              </Select>
              {BulkActionIcon && (
                <Button
                  size="icon"
                  aria-label="Run the action"
                  className="h-8 w-8 shrink-0 cursor-pointer rounded-full"
                  disabled={selected.size === 0 || !!bulkTaskID}
                  onClick={() => void runBulkAction()}
                >
                  <BulkActionIcon className="h-4 w-4" />
                </Button>
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
