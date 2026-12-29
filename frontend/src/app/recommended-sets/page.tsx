import { GetHomeRecommendedSets } from "@/services/home/get";
import { RECOMMENDATIONS_CHANGED } from "@/services/home/recommended-dismiss";
import { GetLibrarySummaries } from "@/services/mediaserver/library-items";
import { Search } from "lucide-react";

import { useCallback, useEffect, useRef, useState } from "react";

import { RecommendedSetCard } from "@/components/home/home-recommended-sets";
import { CustomPagination } from "@/components/shared/custom-pagination";
import {
  type ActiveFilter,
  ChoiceChips,
  FilterPanel,
  FilterSection,
  SegmentedControl,
} from "@/components/shared/filter-panel";
import { MediuxLink } from "@/components/shared/mediux-link";
import { RefreshButton } from "@/components/shared/refresh-button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";

import { cn } from "@/lib/cn";
import { useSearchQueryStore } from "@/lib/stores/global-store-search-query";
import { type RecommendedSetsSort, useRecommendedSetsPageStore } from "@/lib/stores/page-store-recommended-sets";

import { extractInfoFromSearchQuery } from "@/hooks/search-query";
import { useFirstPageOnSearch } from "@/hooks/use-paged-load";
import { useRefreshing } from "@/hooks/use-refreshing";

import type { HomeRecommendedSets, HomeRecommendedSetsQuery } from "@/types/home";
import { DOWNLOAD_IMAGE_TYPE_OPTIONS } from "@/types/ui-options";

const PER_PAGE = 48;
const pageCount = (total: number) => Math.max(1, Math.ceil(total / PER_PAGE));
const GRID = "grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6 2xl:grid-cols-8";

type SetType = NonNullable<HomeRecommendedSetsQuery["type"]>;

const SORTS: { value: RecommendedSetsSort; label: string }[] = [
  { value: "title", label: "Item title" },
  { value: "favorites", label: "Favorites first" },
];

const TYPES: { value: Exclude<SetType, "">; label: string }[] = [
  { value: "movie", label: "Movies" },
  { value: "show", label: "Shows" },
  { value: "collection", label: "Collections" },
];

const FAVORITES_OPTIONS: { value: "favorites"; label: string }[] = [{ value: "favorites", label: "Favorite creators" }];

const WATCHED_OPTIONS: { value: "watched"; label: string }[] = [{ value: "watched", label: "Notify on New Sets" }];

const DISMISSED_OPTIONS: { value: "dismissed"; label: string }[] = [{ value: "dismissed", label: "Dismissed" }];

// The filters and page are kept, so they're the same when you come back
function RecommendedSetsPageContent() {
  const hasHydrated = useRecommendedSetsPageStore((state) => state.hasHydrated);
  return hasHydrated ? <RecommendedSetsPage /> : null;
}

// Every set with the image types your saved items are missing, with filters and pages
function RecommendedSetsPage() {
  const {
    imageType,
    type,
    library,
    favoritesOnly,
    creator,
    watchedOnly,
    dismissed,
    sort,
    page,
    setPage,
    setSort,
    setFilters,
    clearFilters,
  } = useRecommendedSetsPageStore();
  const setImageType = (value: string) => setFilters({ imageType: value });
  const setType = (value: SetType) => setFilters({ type: value });
  const setLibrary = (value: string) => setFilters({ library: value });
  const setFavoritesOnly = (value: boolean) => setFilters({ favoritesOnly: value });
  const setWatchedOnly = (value: boolean) => setFilters({ watchedOnly: value });
  const setDismissed = (value: boolean) => setFilters({ dismissed: value });
  // The main media server's libraries, for the Library filter
  const [libraries, setLibraries] = useState<{ title: string }[]>([]);
  useEffect(() => {
    void GetLibrarySummaries().then(setLibraries);
  }, []);
  // What's typed in the search bar
  const searchQuery = useSearchQueryStore((state) => state.searchQuery);
  const search = extractInfoFromSearchQuery(searchQuery).searchTitle;
  useFirstPageOnSearch(search, setPage);
  const [creatorText, setCreatorText] = useState(creator);
  const [sets, setSets] = useState<HomeRecommendedSets | null>(null);
  const [error, setError] = useState("");
  // A change keeps the sets showing, dimmed, until the new ones are in
  const [loading, setLoading] = useState(false);

  // The creator search waits for typing to stop
  useEffect(() => {
    const timer = setTimeout(() => {
      if (creatorText.trim() !== creator) setFilters({ creator: creatorText.trim() });
    }, 300);
    return () => clearTimeout(timer);
  }, [creatorText, creator, setFilters]);

  // Only the last answer asked for is shown
  const requestRef = useRef(0);
  const load = useCallback(async () => {
    const request = ++requestRef.current;
    const response = await GetHomeRecommendedSets({
      image_type: imageType,
      type,
      library,
      creator,
      search,
      favorites: favoritesOnly,
      watched: watchedOnly,
      dismissed,
      sort: sort === "title" ? "title" : "",
      page,
      per_page: PER_PAGE,
    });
    if (request !== requestRef.current) return true;
    setLoading(false);
    if (response.status === "error") {
      setError(response.error?.message || "Unknown error");
      return false;
    }
    setError("");
    if (response.data) {
      // A dismissal or restore can remove the last page, including a remembered one.
      const lastPage = pageCount(response.data.total);
      if (page > lastPage) {
        setPage(lastPage);
        return true;
      }
      setSets(response.data);
    }
    return true;
  }, [imageType, type, library, creator, search, favoritesOnly, watchedOnly, dismissed, sort, page, setPage]);

  useEffect(() => {
    setLoading(true);
    void load();
    const reload = () => void load();
    window.addEventListener(RECOMMENDATIONS_CHANGED, reload);
    return () => {
      window.removeEventListener(RECOMMENDATIONS_CHANGED, reload);
      requestRef.current += 1;
    };
  }, [load]);

  const [refreshing, refresh] = useRefreshing(load, {
    title: "Loading the latest",
    doneTitle: "Recommended Sets are up to date",
    errorTitle: "Could not load the latest",
  });

  const activeFilters: ActiveFilter[] = [
    ...(imageType
      ? [
          {
            key: "image_type",
            label: `Has ${DOWNLOAD_IMAGE_TYPE_OPTIONS.find((o) => o.value === imageType)?.label ?? imageType}`,
            onRemove: () => setImageType(""),
          },
        ]
      : []),
    ...(type
      ? [{ key: "type", label: TYPES.find((o) => o.value === type)?.label ?? type, onRemove: () => setType("") }]
      : []),
    ...(library ? [{ key: "library", label: `Library: ${library}`, onRemove: () => setLibrary("") }] : []),
    ...(favoritesOnly
      ? [{ key: "favorites", label: "Favorite creators", onRemove: () => setFavoritesOnly(false) }]
      : []),
    ...(creator ? [{ key: "creator", label: `Creator: ${creator}`, onRemove: () => setCreatorText("") }] : []),
    ...(watchedOnly ? [{ key: "watched", label: "Notify on New Sets", onRemove: () => setWatchedOnly(false) }] : []),
    ...(dismissed ? [{ key: "dismissed", label: "Dismissed", onRemove: () => setDismissed(false) }] : []),
  ];

  const clearAll = () => {
    clearFilters();
    setCreatorText("");
  };

  const total = sets?.total ?? 0;
  const totalPages = pageCount(total);

  return (
    <div className="flex w-full flex-col px-4 pt-4 pb-8 sm:px-10">
      <div className="mb-4">
        <h1 className="text-2xl font-semibold">Recommended Sets</h1>
        <p className="text-sm text-muted-foreground">
          Sets on <MediuxLink /> with image types your saved items are missing: types a saved set is waiting on, and
          Download Defaults no saved set has. Each set shows an image of a type it fills.
        </p>
      </div>

      {/* Filters, and how many sets */}
      <div className="mb-4 flex w-full items-center justify-between gap-3">
        <FilterPanel
          title="Sort & Filter"
          triggerLabel="Sort & Filter"
          activeFilters={activeFilters}
          onClearAll={clearAll}
          onReset={clearAll}
          resetLabel="Clear filters"
        >
          <FilterSection title="Sort by">
            <SegmentedControl ariaLabel="Sort by" options={SORTS} value={sort} onChange={setSort} />
          </FilterSection>
          <FilterSection title="Has">
            <ChoiceChips
              options={DOWNLOAD_IMAGE_TYPE_OPTIONS}
              value={imageType}
              onChange={setImageType}
              anyLabel="Any type"
            />
          </FilterSection>
          <FilterSection title="Type">
            <ChoiceChips options={TYPES} value={type} onChange={setType} anyLabel="All" />
          </FilterSection>
          <FilterSection title="Item">
            <ChoiceChips
              options={WATCHED_OPTIONS}
              value={watchedOnly ? "watched" : ""}
              onChange={(value) => setWatchedOnly(value === "watched")}
              anyLabel="Any"
            />
          </FilterSection>
          <FilterSection title="Show">
            <ChoiceChips
              options={DISMISSED_OPTIONS}
              value={dismissed ? "dismissed" : ""}
              onChange={(value) => setDismissed(value === "dismissed")}
              anyLabel="Recommended"
            />
          </FilterSection>
          <FilterSection title="Library">
            <ChoiceChips
              options={libraries.map((summary) => ({ value: summary.title, label: summary.title }))}
              value={library}
              onChange={setLibrary}
              anyLabel="Any"
            />
          </FilterSection>
          <FilterSection title="Creator">
            <ChoiceChips
              options={FAVORITES_OPTIONS}
              value={favoritesOnly ? "favorites" : ""}
              onChange={(value) => setFavoritesOnly(value === "favorites")}
              anyLabel="Anyone"
            />
            <div className="relative mt-2.5">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
              <Input
                value={creatorText}
                onChange={(e) => setCreatorText(e.target.value)}
                placeholder="Part of a username"
                aria-label="Creator"
                className="h-9 pl-8"
              />
            </div>
          </FilterSection>
        </FilterPanel>
        {sets && (
          <p className="text-sm text-muted-foreground tabular-nums">
            {total} {total === 1 ? "set" : "sets"}
          </p>
        )}
      </div>

      {/* The sets */}
      <div className={cn("w-full", loading && sets && "opacity-60 transition-opacity")}>
        {error && !sets ? (
          <p className="text-sm text-muted-foreground">Couldn't get the recommended sets: {error}</p>
        ) : !sets ? (
          <div className={GRID}>
            {Array.from({ length: 16 }, (_, i) => (
              <Skeleton key={i} className="aspect-[2/3] w-full rounded-xl" />
            ))}
          </div>
        ) : sets.sets.length === 0 ? (
          <p className="mt-6 text-center text-muted-foreground">
            {search
              ? `No recommended sets matching "${search}"`
              : dismissed && activeFilters.length === 1
                ? "No dismissed sets"
                : activeFilters.length > 0
                  ? "No recommended sets with these filters"
                  : "No sets have the image types your saved items are missing yet"}
          </p>
        ) : (
          <>
            <div className={GRID}>
              {sets.sets.map((set) => (
                <RecommendedSetCard key={`${set.item.library_title}|${set.item.tmdb_id}|${set.set_id}`} set={set} />
              ))}
            </div>
            <CustomPagination
              currentPage={page}
              totalPages={totalPages}
              setCurrentPage={setPage}
              scrollToTop={true}
              filterItemsLength={total}
              itemsPerPage={PER_PAGE}
            />
          </>
        )}
      </div>
      <RefreshButton onClick={() => void refresh()} refreshing={refreshing} />
    </div>
  );
}

export default RecommendedSetsPageContent;
