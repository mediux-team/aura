import { create } from "zustand";
import { persist } from "zustand/middleware";

import { PageStore } from "@/lib/stores/stores";

import type { Home, HomeNewSets, HomeRecommendedSets } from "@/types/home";

// The last Home page, New Sets and Recommended Sets loaded, shown right away while they load again
interface HomeData_PageStore {
  home: Home | null;
  setHome: (home: Home) => void;
  newSets: HomeNewSets | null;
  setNewSets: (newSets: HomeNewSets | null) => void;
  newCreators: HomeNewSets | null; // New sets by creators new to you
  setNewCreators: (newCreators: HomeNewSets | null) => void;
  recommendedSets: HomeRecommendedSets | null;
  setRecommendedSets: (recommendedSets: HomeRecommendedSets | null) => void;

  // Hydration and Clear
  hasHydrated: boolean;
  hydrate: () => void;
  clear: () => void;
}

export const useHomeDataStore = create<HomeData_PageStore>()(
  persist(
    (set) => ({
      home: null,
      setHome: (home) => set({ home }),
      newSets: null,
      setNewSets: (newSets) => set({ newSets }),
      newCreators: null,
      setNewCreators: (newCreators) => set({ newCreators }),
      recommendedSets: null,
      setRecommendedSets: (recommendedSets) => set({ recommendedSets }),

      // Hydration and Clear
      hasHydrated: false,
      hydrate: () => set({ hasHydrated: true }),

      clear: () => set({ home: null, newSets: null, newCreators: null, recommendedSets: null }),
    }),
    {
      name: "HomeData",
      storage: PageStore,
      partialize: (state) => ({
        home: state.home,
        newSets: state.newSets,
        newCreators: state.newCreators,
        recommendedSets: state.recommendedSets,
      }),
      onRehydrateStorage: () => (state) => {
        state?.hydrate();
      },
    }
  )
);
