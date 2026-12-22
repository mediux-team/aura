import { create } from "zustand";
import { persist } from "zustand/middleware";

import { syncPageView } from "@/lib/stores/page-view-sync";
import { PageStore } from "@/lib/stores/stores";

interface DownloadWindow_PageStore {
  // Show each image beside the one on the media server now
  compareImages: boolean;
  setCompareImages: (compare: boolean) => void;

  // Hydration and Clear
  hasHydrated: boolean;
  hydrate: () => void;
  clear: () => void;
}

export const useDownloadWindowStore = create<DownloadWindow_PageStore>()(
  persist(
    (set) => ({
      compareImages: false,
      setCompareImages: (compareImages) => set({ compareImages }),

      // Hydration and Clear
      hasHydrated: false,
      hydrate: () => set({ hasHydrated: true }),

      clear: () => set({ compareImages: false, hasHydrated: false }),
    }),
    {
      name: "DownloadWindow",
      storage: PageStore,
      partialize: (state) => ({ compareImages: state.compareImages }),
      onRehydrateStorage: () => (state) => {
        state?.hydrate();
      },
    }
  )
);

// The choice is the same on every device
syncPageView("download_window", useDownloadWindowStore, ["compareImages"]);
