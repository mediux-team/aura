import { create } from "zustand";
import { persist } from "zustand/middleware";

import { PageStore } from "@/lib/stores/stores";

import type { HomeNewSetsQuery, HomeNewSetsScope } from "@/types/home";

type NewSetsFilters = {
  type: NonNullable<HomeNewSetsQuery["type"]>;
  library: string; // "missing" for not in your library, or "library:" and its title
  saved: NonNullable<HomeNewSetsQuery["saved"]>;
  status: NonNullable<HomeNewSetsQuery["status"]>;
  favoritesOnly: boolean;
  newToYou: boolean; // Only creators you've never saved or downloaded from
  creator: string;
};

interface NewSets_PageStore extends NewSetsFilters {
  pages: Record<HomeNewSetsScope, number>; // The page shown for Everything and for Your Items
  setFilters: (filters: Partial<NewSetsFilters>) => void; // Goes back to the first pages
  setPage: (scope: HomeNewSetsScope, page: number) => void;
  firstPages: () => void;
  clearFilters: () => void;

  // Hydration and Clear
  hasHydrated: boolean;
  hydrate: () => void;
  clear: () => void;
}

const defaultFilters: NewSetsFilters = {
  type: "",
  library: "",
  saved: "",
  status: "",
  favoritesOnly: false,
  newToYou: false,
  creator: "",
};
const firstPages = { all: 1, library: 1 };

export const useNewSetsPageStore = create<NewSets_PageStore>()(
  persist(
    (set) => ({
      ...defaultFilters,
      pages: firstPages,
      setFilters: (filters) => set({ ...filters, pages: firstPages }),
      setPage: (scope, page) => set((state) => ({ pages: { ...state.pages, [scope]: page } })),
      firstPages: () => set({ pages: firstPages }),
      clearFilters: () => set({ ...defaultFilters, pages: firstPages }),

      hasHydrated: false,
      hydrate: () => set({ hasHydrated: true }),

      clear: () => set({ ...defaultFilters, pages: firstPages }),
    }),
    {
      name: "NewSetsPage",
      storage: PageStore,
      partialize: (state) => ({
        type: state.type,
        library: state.library,
        saved: state.saved,
        status: state.status,
        favoritesOnly: state.favoritesOnly,
        newToYou: state.newToYou,
        creator: state.creator,
        pages: state.pages,
      }),
      onRehydrateStorage: () => (state) => {
        state?.hydrate();
      },
    }
  )
);
