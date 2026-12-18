import { create } from "zustand";
import { persist } from "zustand/middleware";

import { PageStore } from "@/lib/stores/stores";

import type { HomeRecommendedSetsQuery } from "@/types/home";

type RecommendedSetsFilters = {
  imageType: string;
  type: NonNullable<HomeRecommendedSetsQuery["type"]>;
  library: string;
  favoritesOnly: boolean;
  creator: string;
  watchedOnly: boolean; // Only items with Notify on New Sets on
  dismissed: boolean; // The dismissed sets instead
};

interface RecommendedSets_PageStore extends RecommendedSetsFilters {
  page: number;
  setFilters: (filters: Partial<RecommendedSetsFilters>) => void; // Goes back to the first page
  setPage: (page: number) => void;
  clearFilters: () => void;

  // Hydration and Clear
  hasHydrated: boolean;
  hydrate: () => void;
  clear: () => void;
}

const defaultFilters: RecommendedSetsFilters = {
  imageType: "",
  type: "",
  library: "",
  favoritesOnly: false,
  creator: "",
  watchedOnly: false,
  dismissed: false,
};

export const useRecommendedSetsPageStore = create<RecommendedSets_PageStore>()(
  persist(
    (set) => ({
      ...defaultFilters,
      page: 1,
      setFilters: (filters) => set({ ...filters, page: 1 }),
      setPage: (page) => set({ page }),
      clearFilters: () => set({ ...defaultFilters, page: 1 }),

      hasHydrated: false,
      hydrate: () => set({ hasHydrated: true }),

      clear: () => set({ ...defaultFilters, page: 1 }),
    }),
    {
      name: "RecommendedSetsPage",
      storage: PageStore,
      partialize: (state) => ({
        imageType: state.imageType,
        type: state.type,
        library: state.library,
        favoritesOnly: state.favoritesOnly,
        creator: state.creator,
        watchedOnly: state.watchedOnly,
        dismissed: state.dismissed,
        page: state.page,
      }),
      onRehydrateStorage: () => (state) => {
        state?.hydrate();
      },
    }
  )
);
