import { create } from "zustand";
import { persist } from "zustand/middleware";

import { syncPageView } from "@/lib/stores/page-view-sync";
import { PageStore } from "@/lib/stores/stores";

import type { HomeNewSetsScope } from "@/types/home";

// The sections of the Home page, which can be hidden and moved
export type HomeSection = "stats" | "new_sets" | "new_creators" | "recommended_sets" | "recently_added" | "activity";

// The order until it's changed
export const DEFAULT_SECTION_ORDER: HomeSection[] = [
  "stats",
  "new_sets",
  "new_creators",
  "recommended_sets",
  "recently_added",
  "activity",
];

// Every section in the saved order. One added since it was saved goes after the section it follows by default.
export const orderedSections = (saved: HomeSection[]): HomeSection[] => {
  const order = [...new Set(saved)].filter((section) => DEFAULT_SECTION_ORDER.includes(section));
  DEFAULT_SECTION_ORDER.forEach((section, i) => {
    if (!order.includes(section)) order.splice(order.indexOf(DEFAULT_SECTION_ORDER[i - 1]) + 1, 0, section);
  });
  return order;
};

interface HomeSections_PageStore {
  hiddenSections: HomeSection[];
  setSectionHidden: (section: HomeSection, hidden: boolean) => void;
  sectionOrder: HomeSection[]; // Empty for the default order, read it with orderedSections
  setSectionOrder: (order: HomeSection[]) => void;
  resetSections: () => void; // Every section shown, in the default order
  // Whether New Sets shows sets for your items or every set
  newSetsScope: HomeNewSetsScope;
  setNewSetsScope: (scope: HomeNewSetsScope) => void;
  // Whether New Sets shows favorite creators' sets first, else newest first
  newSetsFavoritesFirst: boolean;
  setNewSetsFavoritesFirst: (favoritesFirst: boolean) => void;

  // Hydration and Clear
  hasHydrated: boolean;
  hydrate: () => void;
  clear: () => void;
}

export const useHomeSectionsStore = create<HomeSections_PageStore>()(
  persist(
    (set) => ({
      hiddenSections: [],
      setSectionHidden: (section, hidden) =>
        set((state) => ({
          hiddenSections: hidden
            ? [...state.hiddenSections.filter((s) => s !== section), section]
            : state.hiddenSections.filter((s) => s !== section),
        })),
      sectionOrder: [],
      setSectionOrder: (sectionOrder) => set({ sectionOrder }),
      resetSections: () => set({ hiddenSections: [], sectionOrder: [] }),
      newSetsScope: "all",
      setNewSetsScope: (newSetsScope) => set({ newSetsScope }),
      newSetsFavoritesFirst: false,
      setNewSetsFavoritesFirst: (newSetsFavoritesFirst) => set({ newSetsFavoritesFirst }),

      // Hydration and Clear
      hasHydrated: false,
      hydrate: () => set({ hasHydrated: true }),

      clear: () =>
        set({
          hiddenSections: [],
          sectionOrder: [],
          newSetsScope: "all",
          newSetsFavoritesFirst: false,
          hasHydrated: false,
        }),
    }),
    {
      name: "HomeSections",
      storage: PageStore,
      partialize: (state) => ({
        hiddenSections: state.hiddenSections,
        sectionOrder: state.sectionOrder,
        newSetsScope: state.newSetsScope,
        newSetsFavoritesFirst: state.newSetsFavoritesFirst,
      }),
      onRehydrateStorage: () => (state) => {
        state?.hydrate();
      },
    }
  )
);

// The sections are the same, and New Sets shows the same sets, on every device
syncPageView("home_sections", useHomeSectionsStore, [
  "hiddenSections",
  "sectionOrder",
  "newSetsScope",
  "newSetsFavoritesFirst",
]);
