import { ReturnErrorMessage } from "@/services/api-error-return";
import { GetSavedCollections } from "@/services/database/saved-collections";
import { GetMovieCollections } from "@/services/mediaserver/get-movie-collections";
import { Sparkles } from "lucide-react";

import { useCallback, useEffect, useRef, useState } from "react";

import { CollectionSuggestionsModal } from "@/components/shared/collection-suggestions-modal";
import { CustomPagination } from "@/components/shared/custom-pagination";
import { ErrorMessage } from "@/components/shared/error-message";
import { FilterCollections } from "@/components/shared/filter-collections";
import HomeMediaItemCard, { HOME_CARD_GRID_GAP } from "@/components/shared/media-item-card";
import { HomeMediaItemCardSkeletonGrid } from "@/components/shared/media-item-card-skeleton";
import { RefreshButton } from "@/components/shared/refresh-button";
import { ResponsiveGrid } from "@/components/shared/responsive-grid";
import { Button } from "@/components/ui/button";

import { log } from "@/lib/logger";
import { useOnboardingStore } from "@/lib/stores/global-store-onboarding";
import { useSearchQueryStore } from "@/lib/stores/global-store-search-query";
import { useCollectionsPageStore } from "@/lib/stores/page-store-collections";

import { searchItems } from "@/hooks/search-query";
import { useRefreshing } from "@/hooks/use-refreshing";

import type { APIResponse } from "@/types/api/api-response";
import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";

export interface CollectionItem {
  rating_key: string;
  index: string;
  title: string;
  summary?: string;
  child_count: number;
  media_items: MediaItem[];
  library_title?: string;
  added_at?: number; // When it was added to the media server, not on Tofa
  newest_movie_added_at?: number; // When its newest movie was added, only in the list of collections
}

const SORT_OPTIONS = ["title", "numberOfItems", "dateAdded", "newestMovie"];

export default function CollectionsPage() {
  const isMounted = useRef(false);

  // -------------------------------
  // States
  // -------------------------------
  // Search
  const { searchQuery } = useSearchQueryStore();
  const prevSearchQuery = useRef(searchQuery);

  // Loading & Error
  const [error, setError] = useState<APIResponse<unknown> | null>(null);
  const [fullyLoaded, setFullyLoaded] = useState<boolean>(false);

  const [collectionItems, setCollectionItems] = useState<CollectionItem[]>([]);

  // The collections with saved images, by library and rating key
  const [savedKeys, setSavedKeys] = useState<Set<string>>(new Set());

  // The collections your movie libraries could have, Tofa makes its own
  const [suggestionsOpen, setSuggestionsOpen] = useState(false);
  const mediaServerType = useOnboardingStore((state) => state.status?.current_setup?.media_server?.type);
  const createsCollections = mediaServerType !== "Tofa";

  // State to track the CollectionsPageStore values
  const {
    filteredLibraries,
    setFilteredLibraries,
    savedFilter,
    setSavedFilter,
    currentPage,
    setCurrentPage,
    itemsPerPage,
    setItemsPerPage,
    sortOption,
    setSortOption,
    sortOrder,
    setSortOrder,
    filteredAndSortedCollectionItems,
    setFilteredAndSortedCollectionItems,
  } = useCollectionsPageStore();

  // -------------------------------
  // Derived values
  // -------------------------------
  const paginatedItems = filteredAndSortedCollectionItems.slice(
    (currentPage - 1) * itemsPerPage,
    currentPage * itemsPerPage
  );
  const totalPages = Math.ceil(filteredAndSortedCollectionItems.length / itemsPerPage);
  const hasCollections = collectionItems.some((item) => item.child_count > 0);

  // Tofa doesn't say when a collection was added
  const hasAddedDates = collectionItems.some((item) => item.added_at);

  // Sort by title when the page doesn't have the sort option
  useEffect(() => {
    const noDates = sortOption === "dateAdded" && collectionItems.length > 0 && !hasAddedDates;
    if (!SORT_OPTIONS.includes(sortOption) || noDates) {
      setSortOption("title");
      setSortOrder("asc");
    }
  }, [sortOption, setSortOption, setSortOrder, collectionItems.length, hasAddedDates]);

  // Get the collections, keeping the old ones showing during a refresh
  const fetchCollections = useCallback(async (keepShowing: boolean) => {
    if (isMounted.current && !keepShowing) return;
    setError(null);
    if (!keepShowing) {
      setFullyLoaded(false);
      setCollectionItems([]);
    }
    try {
      const [response, saved] = await Promise.all([GetMovieCollections(), GetSavedCollections()]);
      if (saved.status !== "error") {
        setSavedKeys(
          new Set(
            (saved.data?.collections ?? [])
              .filter((c) => c.collection)
              .map((c) => `${c.library_title}|${c.collection?.rating_key}`)
          )
        );
      }
      if (response.status === "error") {
        setError(response);
        setFullyLoaded(true);
        return false;
      }

      const fetchedCollectionItems = response.data?.collections || [];

      log("INFO", "Collections Page", "Fetched Collection Items:", `Fetched ${fetchedCollectionItems.length} items`, {
        fetchedCollectionItems,
      });
      setCollectionItems(fetchedCollectionItems);
      setFullyLoaded(true);
      return true;
    } catch (error) {
      setError(ReturnErrorMessage<unknown>(error));
      return false;
    } finally {
      isMounted.current = false;
    }
  }, []);

  useEffect(() => {
    fetchCollections(false);
    isMounted.current = true;
  }, [fetchCollections]);

  const [refreshing, handleRefresh] = useRefreshing(() => fetchCollections(true), {
    title: "Loading collections",
    doneTitle: "Collections loaded",
    errorTitle: "Could not load collections",
    detail: "From the media server",
  });

  useEffect(() => {
    if (searchQuery !== prevSearchQuery.current) {
      setCurrentPage(1);
      prevSearchQuery.current = searchQuery;
    }
  }, [searchQuery, setCurrentPage]);

  // Filter Items
  useEffect(() => {
    const filterAndSortItems = async () => {
      let items = [...collectionItems];

      // Filter out items with no ChildCount
      items = items.filter((item) => item.child_count > 0);

      // Sort items by Title
      if (sortOption === "title") {
        if (sortOrder === "asc") {
          items.sort((a, b) => a.title.localeCompare(b.title));
        } else if (sortOrder === "desc") {
          items.sort((a, b) => b.title.localeCompare(a.title));
        }
      } else if (sortOption === "numberOfItems") {
        if (sortOrder === "asc") {
          items.sort((a, b) => a.child_count - b.child_count);
        } else if (sortOrder === "desc") {
          items.sort((a, b) => b.child_count - a.child_count);
        }
      } else if (sortOption === "dateAdded" || sortOption === "newestMovie") {
        const date = (item: CollectionItem) =>
          (sortOption === "dateAdded" ? item.added_at : item.newest_movie_added_at) ?? 0;
        items.sort((a, b) => {
          // The ones without a date are last both ways
          if (!date(a) !== !date(b)) return date(a) ? -1 : 1;
          const byDate = sortOrder === "asc" ? date(a) - date(b) : date(b) - date(a);
          return byDate || a.title.localeCompare(b.title);
        });
      }

      // Filter by Libraries
      if (filteredLibraries.length > 0) {
        items = items.filter((item) => item.library_title && filteredLibraries.includes(item.library_title));
      }

      // Filter by whether the collection images are saved
      if (savedFilter) {
        items = items.filter(
          (item) => savedKeys.has(`${item.library_title}|${item.rating_key}`) === (savedFilter === "saved")
        );
      }

      // Filter out items by search
      const filteredItems = searchItems(items, searchQuery, {
        getTitle: (item) => item.title,
        getLibraryTitle: (item) => item.library_title,
        getID: (item) => item.rating_key,
      });

      // Store the filtered and sorted items in local storage
      setFilteredAndSortedCollectionItems(filteredItems);
    };

    filterAndSortItems();
  }, [
    collectionItems,
    filteredLibraries,
    savedFilter,
    savedKeys,
    sortOption,
    sortOrder,
    setFilteredAndSortedCollectionItems,
    searchQuery,
  ]);

  if (error) {
    return <ErrorMessage error={error} />;
  }

  return (
    <div className="flex items-center justify-center">
      {fullyLoaded ? (
        <div className="pb-4 px-4 sm:px-10 w-full">
          {/* Filter & Sort Controls (left), and the collections to create (right) */}
          <div className="w-full flex flex-wrap items-center justify-between gap-2 mb-4 mt-4">
            <FilterCollections
              librarySections={[...new Set(collectionItems.map((item) => item.library_title || "Unknown"))]}
              filteredLibraries={filteredLibraries}
              setFilteredLibraries={setFilteredLibraries}
              savedFilter={savedFilter}
              setSavedFilter={setSavedFilter}
              sortOption={sortOption}
              setSortOption={setSortOption}
              sortOrder={sortOrder}
              setSortOrder={setSortOrder}
              hasAddedDates={hasAddedDates}
              setCurrentPage={setCurrentPage}
              itemsPerPage={itemsPerPage}
              setItemsPerPage={setItemsPerPage}
            />
            {createsCollections && (
              <Button variant="outline" className="cursor-pointer gap-2" onClick={() => setSuggestionsOpen(true)}>
                <Sparkles className="h-4 w-4" />
                Collections to Create
              </Button>
            )}
          </div>
          {createsCollections && (
            <CollectionSuggestionsModal
              open={suggestionsOpen}
              onOpenChange={setSuggestionsOpen}
              onCreated={() => void fetchCollections(true)}
            />
          )}

          {/* No collections on the media server yet */}
          {!hasCollections && (
            <div className="mt-10 flex flex-col items-center gap-3 text-center">
              <p className="text-muted-foreground">Your media server has no collections yet.</p>
              {createsCollections && (
                <Button className="cursor-pointer gap-2" onClick={() => setSuggestionsOpen(true)}>
                  <Sparkles className="h-4 w-4" />
                  Find collections to create
                </Button>
              )}
            </div>
          )}

          {/* Grid of Cards */}
          <ResponsiveGrid size="regular" className={HOME_CARD_GRID_GAP}>
            {paginatedItems.length === 0 &&
            fullyLoaded &&
            (searchQuery || filteredLibraries.length > 0 || savedFilter) ? (
              <div className="col-span-full text-center text-red-500">
                <ErrorMessage
                  error={ReturnErrorMessage<string>(
                    `No${savedFilter === "saved" ? " saved" : savedFilter === "not_saved" ? " unsaved" : ""} collection items found${searchQuery ? ` matching "${searchQuery}"` : ""} in ${
                      filteredLibraries.length > 0 ? filteredLibraries.join(", ") : "any library"
                    }`
                  )}
                />
              </div>
            ) : (
              paginatedItems.map((item, index) => (
                <HomeMediaItemCard
                  key={`${item.library_title}-${item.rating_key}`}
                  item={item}
                  priority={index < 6}
                  saved={savedKeys.has(`${item.library_title}|${item.rating_key}`)}
                />
              ))
            )}
          </ResponsiveGrid>

          {/* Pagination */}
          {hasCollections && (
            <CustomPagination
              currentPage={currentPage}
              totalPages={totalPages}
              setCurrentPage={setCurrentPage}
              scrollToTop={true}
              filterItemsLength={filteredAndSortedCollectionItems.length}
              itemsPerPage={itemsPerPage}
            />
          )}

          {/* Refresh Button */}
          <RefreshButton onClick={() => void handleRefresh()} refreshing={refreshing} />
        </div>
      ) : (
        <div className="mt-6 w-full px-4 sm:px-10">
          <HomeMediaItemCardSkeletonGrid />
        </div>
      )}
    </div>
  );
}
