import { create } from "zustand";
import { persist } from "zustand/middleware";

import { syncPageView } from "@/lib/stores/page-view-sync";
import { PageStore } from "@/lib/stores/stores";

import type { PaginationStore, SortStore } from "@/types/store-interfaces";
import type {
  TYPE_FILTER_AUTO_DOWNLOAD_OPTIONS,
  TYPE_FILTER_MEDIA_ITEM_ON_SERVER_OPTIONS,
  TYPE_SORT_ORDER_OPTIONS,
} from "@/types/ui-options";

interface SavedStandalone_PageStore
  extends SortStore<string, TYPE_SORT_ORDER_OPTIONS>, PaginationStore<number, number> {
  filteredLibraries: string[];
  setFilteredLibraries: (libraries: string[]) => void;

  // Like season_poster
  filteredTypes: string[];
  setFilteredTypes: (types: string[]) => void;

  filterAutoDownload: TYPE_FILTER_AUTO_DOWNLOAD_OPTIONS;
  setFilterAutoDownload: (value: TYPE_FILTER_AUTO_DOWNLOAD_OPTIONS) => void;

  filterOnServer: TYPE_FILTER_MEDIA_ITEM_ON_SERVER_OPTIONS;
  setFilterOnServer: (value: TYPE_FILTER_MEDIA_ITEM_ON_SERVER_OPTIONS) => void;

  // Only the ones no longer on MediUX
  filterRemovedOnly: boolean;
  setFilterRemovedOnly: (value: boolean) => void;

  // Only the ones that changed on a media server
  filterChangedOnly: boolean;
  setFilterChangedOnly: (value: boolean) => void;

  filteredCreators: string[];
  setFilteredCreators: (creators: string[]) => void;

  hasHydrated: boolean;
  hydrate: () => void;
  clear: () => void;
}

const defaults = {
  sortOption: "title",
  sortOrder: "asc" as TYPE_SORT_ORDER_OPTIONS,
  currentPage: 1,
  itemsPerPage: 20,
  filteredLibraries: [],
  filteredTypes: [],
  filterAutoDownload: "" as TYPE_FILTER_AUTO_DOWNLOAD_OPTIONS,
  filterOnServer: "" as TYPE_FILTER_MEDIA_ITEM_ON_SERVER_OPTIONS,
  filterRemovedOnly: false,
  filterChangedOnly: false,
  filteredCreators: [],
};

export const useSavedStandalonePageStore = create<SavedStandalone_PageStore>()(
  persist(
    (set) => ({
      ...defaults,
      setSortOption: (option) => set({ sortOption: option }),
      setSortOrder: (order) => set({ sortOrder: order }),
      setCurrentPage: (page) => set({ currentPage: page }),
      setItemsPerPage: (itemsPerPage) => set({ itemsPerPage }),
      setFilteredLibraries: (libraries) => set({ filteredLibraries: libraries }),
      setFilteredTypes: (types) => set({ filteredTypes: types }),
      setFilterAutoDownload: (value) => set({ filterAutoDownload: value }),
      setFilterOnServer: (value) => set({ filterOnServer: value }),
      setFilterRemovedOnly: (value) => set({ filterRemovedOnly: value }),
      setFilterChangedOnly: (value) => set({ filterChangedOnly: value }),
      setFilteredCreators: (creators) => set({ filteredCreators: creators }),

      hasHydrated: false,
      hydrate: () => set({ hasHydrated: true }),
      clear: () => set({ ...defaults, hasHydrated: false }),
    }),
    {
      name: "SavedStandalone",
      storage: PageStore,
      partialize: (state) => ({
        sortOption: state.sortOption,
        sortOrder: state.sortOrder,
        currentPage: state.currentPage,
        itemsPerPage: state.itemsPerPage,
        filteredLibraries: state.filteredLibraries,
        filteredTypes: state.filteredTypes,
        filterAutoDownload: state.filterAutoDownload,
        filterOnServer: state.filterOnServer,
        filterRemovedOnly: state.filterRemovedOnly,
        filterChangedOnly: state.filterChangedOnly,
        filteredCreators: state.filteredCreators,
      }),
      onRehydrateStorage: () => (state) => {
        state?.hydrate();
      },
    }
  )
);

// The sort and filter options are the same on every device
syncPageView("saved_standalone", useSavedStandalonePageStore, [
  "sortOption",
  "sortOrder",
  "itemsPerPage",
  "filteredLibraries",
  "filteredTypes",
  "filterAutoDownload",
  "filterOnServer",
  "filterRemovedOnly",
  "filterChangedOnly",
  "filteredCreators",
]);
