import { GetHomeRecommendedSets } from "@/services/home/get";
import { GetLibrarySummaries } from "@/services/mediaserver/library-items";
import { Search } from "lucide-react";

import { useCallback, useEffect, useRef, useState } from "react";

import { RecommendedSetCard } from "@/components/home/home-recommended-sets";
import { CustomPagination } from "@/components/shared/custom-pagination";
import { type ActiveFilter, ChoiceChips, FilterPanel, FilterSection } from "@/components/shared/filter-panel";
import { MediuxLink } from "@/components/shared/mediux-link";
import { RefreshButton } from "@/components/shared/refresh-button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";

import { cn } from "@/lib/cn";

import { useRefreshing } from "@/hooks/use-refreshing";

import type { HomeRecommendedSets, HomeRecommendedSetsQuery } from "@/types/home";
import { DOWNLOAD_IMAGE_TYPE_OPTIONS } from "@/types/ui-options";

const PER_PAGE = 48;
const GRID = "grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6 2xl:grid-cols-8";

type SetType = NonNullable<HomeRecommendedSetsQuery["type"]>;

const TYPES: { value: Exclude<SetType, "">; label: string }[] = [
  { value: "movie", label: "Movies" },
  { value: "show", label: "Shows" },
  { value: "collection", label: "Collections" },
];

const FAVORITES_OPTIONS: { value: "favorites"; label: string }[] = [{ value: "favorites", label: "Favorite creators" }];

// Every set with the image types your saved items are missing, with filters and pages
function RecommendedSetsPage() {
  const [imageType, setImageType] = useState("");
  const [type, setType] = useState<SetType>("");
  const [library, setLibrary] = useState("");
  const [favoritesOnly, setFavoritesOnly] = useState(false);
  // The main media server's libraries, for the Library filter
  const [libraries, setLibraries] = useState<{ title: string }[]>([]);
  useEffect(() => {
    void GetLibrarySummaries().then(setLibraries);
  }, []);
  const [creatorText, setCreatorText] = useState("");
  const [creator, setCreator] = useState("");
  const [page, setPage] = useState(1);
  const [sets, setSets] = useState<HomeRecommendedSets | null>(null);
  const [error, setError] = useState("");
  // A change keeps the sets showing, dimmed, until the new ones are in
  const [loading, setLoading] = useState(false);

  // The creator search waits for typing to stop
  useEffect(() => {
    const timer = setTimeout(() => {
      setCreator(creatorText.trim());
      setPage(1);
    }, 300);
    return () => clearTimeout(timer);
  }, [creatorText]);

  // Only the last answer asked for is shown
  const requestRef = useRef(0);
  const load = useCallback(async () => {
    const request = ++requestRef.current;
    const response = await GetHomeRecommendedSets({
      image_type: imageType,
      type,
      library,
      creator,
      favorites: favoritesOnly,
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
    if (response.data) setSets(response.data);
    return true;
  }, [imageType, type, library, creator, favoritesOnly, page]);

  useEffect(() => {
    setLoading(true);
    void load();
  }, [load]);

  const [refreshing, refresh] = useRefreshing(load, {
    title: "Loading the latest",
    doneTitle: "Recommended Sets are up to date",
    errorTitle: "Could not load the latest",
  });

  // Every change goes back to the first page
  const apply =
    <T,>(set: (value: T) => void) =>
    (value: T) => {
      set(value);
      setPage(1);
    };

  const activeFilters: ActiveFilter[] = [
    ...(imageType
      ? [
          {
            key: "image_type",
            label: `Has ${DOWNLOAD_IMAGE_TYPE_OPTIONS.find((o) => o.value === imageType)?.label ?? imageType}`,
            onRemove: () => apply(setImageType)(""),
          },
        ]
      : []),
    ...(type
      ? [{ key: "type", label: TYPES.find((o) => o.value === type)?.label ?? type, onRemove: () => apply(setType)("") }]
      : []),
    ...(library ? [{ key: "library", label: `Library: ${library}`, onRemove: () => apply(setLibrary)("") }] : []),
    ...(favoritesOnly
      ? [{ key: "favorites", label: "Favorite creators", onRemove: () => apply(setFavoritesOnly)(false) }]
      : []),
    ...(creator ? [{ key: "creator", label: `Creator: ${creator}`, onRemove: () => setCreatorText("") }] : []),
  ];

  const clearAll = () => {
    setImageType("");
    setType("");
    setLibrary("");
    setFavoritesOnly(false);
    setCreatorText("");
    setPage(1);
  };

  const total = sets?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PER_PAGE));

  return (
    <div className="flex w-full flex-col px-4 pt-4 pb-8 sm:px-10">
      <div className="mb-4">
        <h1 className="text-2xl font-semibold">Recommended Sets</h1>
        <p className="text-sm text-muted-foreground">
          Sets on <MediuxLink /> with image types your saved items are missing: types a saved set is waiting on, and
          Download Defaults no saved set has. Favorite creators first, then the sets that fill the most types.
        </p>
      </div>

      {/* Filters, and how many sets */}
      <div className="mb-4 flex w-full items-center justify-between gap-3">
        <FilterPanel
          title="Filter"
          triggerLabel="Filter"
          activeFilters={activeFilters}
          onClearAll={clearAll}
          onReset={clearAll}
          resetLabel="Clear filters"
        >
          <FilterSection title="Has">
            <ChoiceChips
              options={DOWNLOAD_IMAGE_TYPE_OPTIONS}
              value={imageType}
              onChange={apply(setImageType)}
              anyLabel="Any type"
            />
          </FilterSection>
          <FilterSection title="Type">
            <ChoiceChips options={TYPES} value={type} onChange={apply(setType)} anyLabel="All" />
          </FilterSection>
          <FilterSection title="Library">
            <ChoiceChips
              options={libraries.map((summary) => ({ value: summary.title, label: summary.title }))}
              value={library}
              onChange={apply(setLibrary)}
              anyLabel="Any"
            />
          </FilterSection>
          <FilterSection title="Creator">
            <ChoiceChips
              options={FAVORITES_OPTIONS}
              value={favoritesOnly ? "favorites" : ""}
              onChange={(value) => apply(setFavoritesOnly)(value === "favorites")}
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
          <p className="text-sm text-muted-foreground">Couldn&apos;t get the recommended sets: {error}</p>
        ) : !sets ? (
          <div className={GRID}>
            {Array.from({ length: 16 }, (_, i) => (
              <Skeleton key={i} className="aspect-[2/3] w-full rounded-xl" />
            ))}
          </div>
        ) : sets.sets.length === 0 ? (
          <p className="mt-6 text-center text-muted-foreground">
            {activeFilters.length > 0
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

export default RecommendedSetsPage;
