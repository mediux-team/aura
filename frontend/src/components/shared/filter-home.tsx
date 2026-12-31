import { serverTakesImage } from "@/components/shared/compare-images";
import {
  type ActiveFilter,
  ChoiceChips,
  FilterPanel,
  FilterSection,
  PerPageField,
  SectionAction,
  SegmentedControl,
  SortField,
  ToggleChips,
} from "@/components/shared/filter-panel";

import { useOnboardingStore } from "@/lib/stores/global-store-onboarding";
import { useSearchQueryStore } from "@/lib/stores/global-store-search-query";
import { useHomePageStore } from "@/lib/stores/page-store-home";

import type { LibrarySection } from "@/types/media-and-posters/media-item-and-library";
import type {
  TYPE_FILTER_IGNORED_OPTIONS,
  TYPE_HOME_PAGE_FILTER_HAS_SETS_AVAILABLE_OPTIONS,
  TYPE_HOME_PAGE_FILTER_IN_DB_OPTIONS,
  TYPE_MISSING_IMAGE_TYPE_OPTIONS,
} from "@/types/ui-options";
import { FILTER_IGNORED_OPTIONS, HOME_PAGE_FILTER_IN_DB_OPTIONS, MISSING_IMAGE_TYPE_OPTIONS } from "@/types/ui-options";

type HomeFilterProps = {
  // Filtering
  librarySections: LibrarySection[];
  filteredLibraries: string[];
  setFilteredLibraries: (libs: string[]) => void;
  filterInDB: TYPE_HOME_PAGE_FILTER_IN_DB_OPTIONS;
  setFilterInDB: (filter: TYPE_HOME_PAGE_FILTER_IN_DB_OPTIONS) => void;
  filterIgnored: TYPE_FILTER_IGNORED_OPTIONS;
  setFilterIgnored: (ignored: TYPE_FILTER_IGNORED_OPTIONS) => void;
  hasSetsAvailableFilter: TYPE_HOME_PAGE_FILTER_HAS_SETS_AVAILABLE_OPTIONS;
  setHasSetsAvailableFilter: (filter: TYPE_HOME_PAGE_FILTER_HAS_SETS_AVAILABLE_OPTIONS) => void;
  filterWatching: boolean; // Only the items set to Notify on New Sets
  setFilterWatching: (watching: boolean) => void;
  filterMissingType: TYPE_MISSING_IMAGE_TYPE_OPTIONS | ""; // Only the saved items without an image of this type
  setFilterMissingType: (type: TYPE_MISSING_IMAGE_TYPE_OPTIONS | "") => void;
  filterWithoutTMDB: boolean; // Only the items without a TMDB ID
  setFilterWithoutTMDB: (withoutTMDB: boolean) => void;
  withoutTMDBCount: number;

  // Sorting
  hasUpdatedAt: boolean;
  hasEpisodeAddedAt: boolean;
  sortOption: string;
  setSortOption: (option: string) => void;
  sortOrder: "asc" | "desc";
  setSortOrder: (order: "asc" | "desc") => void;

  // Items Per Page
  setCurrentPage: (page: number) => void;
  itemsPerPage: number;
  setItemsPerPage: (num: number) => void;
};

const HAS_SETS_OPTIONS: { value: TYPE_HOME_PAGE_FILTER_HAS_SETS_AVAILABLE_OPTIONS; label: string }[] = [
  { value: "", label: "Any" },
  { value: "hasSetsAvailable", label: "Has sets" },
  { value: "noSetsAvailable", label: "No sets" },
];

// Ignored items are never in the database, so these two filters turn each other off
const IGNORED_ONLY = ["ignored", "always", "until-set-available", "until-new-set-available"];

export function FilterHome({
  librarySections,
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
  filterMissingType,
  setFilterMissingType,
  filterWithoutTMDB,
  setFilterWithoutTMDB,
  withoutTMDBCount,

  hasUpdatedAt,
  hasEpisodeAddedAt,
  sortOption,
  setSortOption,
  sortOrder,
  setSortOrder,

  setCurrentPage,
  itemsPerPage,
  setItemsPerPage,
}: HomeFilterProps) {
  const { searchQuery, setSearchQuery } = useSearchQueryStore();
  const serverType = useOnboardingStore((state) => state.status?.current_setup?.media_server?.type) ?? "";

  // Items without a TMDB ID have no sets, so the set filters turn it off
  const changeInDB = (value: TYPE_HOME_PAGE_FILTER_IN_DB_OPTIONS) => {
    setFilterInDB(value);
    if (value) setFilterWithoutTMDB(false);
    if (value === "inDB" && IGNORED_ONLY.includes(filterIgnored)) setFilterIgnored("");
    if (value === "notInDB") setFilterMissingType("");
    setCurrentPage(1);
  };
  const changeIgnored = (value: TYPE_FILTER_IGNORED_OPTIONS) => {
    setFilterIgnored(value);
    if (value) setFilterWithoutTMDB(false);
    if (IGNORED_ONLY.includes(value)) {
      if (filterInDB === "inDB") setFilterInDB("");
      setFilterMissingType("");
    }
    setCurrentPage(1);
  };
  const changeWatching = (watching: boolean) => {
    setFilterWatching(watching);
    if (watching) setFilterWithoutTMDB(false);
    setCurrentPage(1);
  };
  // Only saved items count, so the filters for other items are turned off
  const changeMissingType = (type: TYPE_MISSING_IMAGE_TYPE_OPTIONS | "") => {
    setFilterMissingType(type);
    if (type) {
      setFilterWithoutTMDB(false);
      if (filterInDB === "notInDB") setFilterInDB("");
      if (IGNORED_ONLY.includes(filterIgnored)) setFilterIgnored("");
    }
    setCurrentPage(1);
  };
  const changeSetsAvailable = (value: TYPE_HOME_PAGE_FILTER_HAS_SETS_AVAILABLE_OPTIONS) => {
    setHasSetsAvailableFilter(value);
    if (value) setFilterWithoutTMDB(false);
    setCurrentPage(1);
  };
  const changeWithoutTMDB = (withoutTMDB: boolean) => {
    setFilterWithoutTMDB(withoutTMDB);
    if (withoutTMDB) {
      setFilterInDB("");
      setFilterIgnored("");
      setHasSetsAvailableFilter("");
      setFilterWatching(false);
      setFilterMissingType("");
    }
    setCurrentPage(1);
  };

  const missingTypeLabel = MISSING_IMAGE_TYPE_OPTIONS.find((o) => o.value === filterMissingType)?.label;

  const activeFilters: ActiveFilter[] = [
    ...(searchQuery ? [{ key: "search", label: `“${searchQuery}”`, onRemove: () => setSearchQuery("") }] : []),
    ...filteredLibraries.map((library) => ({
      key: `library-${library}`,
      label: library,
      onRemove: () => {
        setFilteredLibraries(filteredLibraries.filter((l) => l !== library));
        setCurrentPage(1);
      },
    })),
    ...(filterInDB
      ? [
          {
            key: "in-db",
            label: HOME_PAGE_FILTER_IN_DB_OPTIONS.find((o) => o.value === filterInDB)?.label ?? filterInDB,
            onRemove: () => changeInDB(""),
          },
        ]
      : []),
    ...(filterIgnored
      ? [
          {
            key: "ignored",
            label: FILTER_IGNORED_OPTIONS.find((o) => o.value === filterIgnored)?.label ?? filterIgnored,
            onRemove: () => changeIgnored(""),
          },
        ]
      : []),
    ...(hasSetsAvailableFilter
      ? [
          {
            key: "has-sets",
            label: hasSetsAvailableFilter === "hasSetsAvailable" ? "Has sets" : "No sets",
            onRemove: () => changeSetsAvailable(""),
          },
        ]
      : []),
    ...(filterWatching
      ? [
          {
            key: "watching",
            label: "Notify on new sets",
            onRemove: () => changeWatching(false),
          },
        ]
      : []),
    ...(filterMissingType
      ? [
          {
            key: "missing-type",
            label: `Missing ${missingTypeLabel ?? filterMissingType}`,
            onRemove: () => changeMissingType(""),
          },
        ]
      : []),
    ...(filterWithoutTMDB
      ? [{ key: "without-tmdb", label: "No TMDB ID", onRemove: () => changeWithoutTMDB(false) }]
      : []),
  ];

  const clearAll = () => {
    setSearchQuery("");
    setFilteredLibraries([]);
    setFilterInDB("");
    setFilterIgnored("");
    setHasSetsAvailableFilter("");
    setFilterWatching(false);
    setFilterMissingType("");
    setFilterWithoutTMDB(false);
    setCurrentPage(1);
  };

  return (
    <FilterPanel
      title="Sort & Filter"
      triggerLabel="Sort & Filter"
      activeFilters={activeFilters}
      onClearAll={clearAll}
      onReset={() => useHomePageStore.getState().resetToDefaults()}
      resetLabel="Reset to defaults"
    >
      <FilterSection title="Sort by">
        <SortField
          options={[
            { value: "dateAdded", label: "Date added", type: "date" },
            ...(hasUpdatedAt ? [{ value: "dateUpdated", label: "Date updated", type: "date" as const }] : []),
            ...(hasEpisodeAddedAt
              ? [{ value: "newEpisodeAdded", label: "Recently updated", type: "date" as const }]
              : []),
            { value: "dateReleased", label: "Date released", type: "date" },
            { value: "title", label: "Title", type: "string" },
          ]}
          sortOption={sortOption}
          sortOrder={sortOrder}
          onSortOptionChange={setSortOption}
          onSortOrderChange={setSortOrder}
        />
      </FilterSection>

      <FilterSection title="Per page">
        <PerPageField
          value={itemsPerPage}
          onChange={(n) => {
            setItemsPerPage(n);
            setCurrentPage(1);
          }}
        />
      </FilterSection>

      {librarySections.length > 1 && (
        <FilterSection
          title="Libraries"
          action={
            filteredLibraries.length > 0 && (
              <SectionAction
                onClick={() => {
                  setFilteredLibraries([]);
                  setCurrentPage(1);
                }}
              >
                Show all
              </SectionAction>
            )
          }
          hint={filteredLibraries.length === 0 ? "Showing every library." : undefined}
        >
          <ToggleChips
            options={librarySections.map((section) => ({ value: section.title, label: section.title }))}
            values={filteredLibraries}
            onChange={(values) => {
              setFilteredLibraries(values);
              setCurrentPage(1);
            }}
          />
        </FilterSection>
      )}

      <FilterSection title="In database">
        <SegmentedControl
          ariaLabel="In database"
          options={[
            { value: "" as TYPE_HOME_PAGE_FILTER_IN_DB_OPTIONS, label: "Any" },
            { value: "inDB" as TYPE_HOME_PAGE_FILTER_IN_DB_OPTIONS, label: "In database" },
            { value: "notInDB" as TYPE_HOME_PAGE_FILTER_IN_DB_OPTIONS, label: "Not in database" },
          ]}
          value={filterInDB}
          onChange={changeInDB}
        />
      </FilterSection>

      <FilterSection
        title="Missing image type"
        hint={
          filterMissingType === "some_titlecards"
            ? "Saved Shows missing titlecards for some of their episodes."
            : filterMissingType === "some_season_posters"
              ? "Saved Shows missing posters for some of their seasons."
              : missingTypeLabel && `Saved Items with no '${missingTypeLabel}' image in any saved set.`
        }
      >
        <ChoiceChips
          anyLabel="Any"
          options={MISSING_IMAGE_TYPE_OPTIONS.filter((option) => serverTakesImage(serverType, option.value))}
          value={filterMissingType}
          onChange={changeMissingType}
        />
      </FilterSection>

      <FilterSection title="New set notifications">
        <SegmentedControl
          ariaLabel="New set notifications"
          options={[
            { value: "", label: "Any" },
            { value: "on", label: "Notify on new sets" },
          ]}
          value={filterWatching ? "on" : ""}
          onChange={(value) => changeWatching(value === "on")}
        />
      </FilterSection>

      <FilterSection title="Sets available">
        <SegmentedControl
          ariaLabel="Sets available"
          options={HAS_SETS_OPTIONS}
          value={hasSetsAvailableFilter}
          onChange={changeSetsAvailable}
        />
      </FilterSection>

      <FilterSection title="Ignored">
        <ChoiceChips anyLabel="Any" options={FILTER_IGNORED_OPTIONS} value={filterIgnored} onChange={changeIgnored} />
      </FilterSection>

      {/* Only when there are some, aura can't find sets for them */}
      {(withoutTMDBCount > 0 || filterWithoutTMDB) && (
        <FilterSection
          title="TMDB ID"
          hint="Items without a TMDB ID are left out everywhere else. Fix their match on your media server."
        >
          <SegmentedControl
            ariaLabel="TMDB ID"
            options={[
              { value: "", label: "Has a TMDB ID" },
              { value: "missing", label: `No TMDB ID (${withoutTMDBCount})` },
            ]}
            value={filterWithoutTMDB ? "missing" : ""}
            onChange={(value) => changeWithoutTMDB(value === "missing")}
          />
        </FilterSection>
      )}
    </FilterPanel>
  );
}
