import type { CollectionItem } from "@/app/collections/page";
import { create } from "zustand";
import { persist } from "zustand/middleware";

import { GlobalStore } from "@/lib/stores/stores";

import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";

// Only what a search result shows and its page needs to open
type RecentMediaItem = Pick<
  MediaItem,
  "tmdb_id" | "library_title" | "edition" | "rating_key" | "type" | "title" | "year"
>;
type RecentCollection = Pick<CollectionItem, "rating_key" | "index" | "title" | "child_count" | "library_title">;

export type RecentItem =
  | { kind: "media"; item: RecentMediaItem }
  | { kind: "collection"; collection: RecentCollection }
  | { kind: "creator"; username: string };

// How many the search bar shows
export const RECENT_ITEMS_SHOWN = 8;

// recentItemKey is the same each time an item is opened. Silo can change an item's rating key, so its TMDB ID is used.
export const recentItemKey = (recent: RecentItem) => {
  if (recent.kind === "creator") return `creator:${recent.username.toLowerCase()}`;
  if (recent.kind === "collection") return `collection:${recent.collection.rating_key}`;
  const { tmdb_id, library_title, edition, rating_key } = recent.item;
  return tmdb_id ? `media:${library_title}:${tmdb_id}:${edition ?? ""}` : `media:${rating_key}`;
};

interface RecentItemsStore {
  recentItems: RecentItem[]; // The last opened first
  addMediaItem: (item: MediaItem) => void;
  addCollection: (collection: CollectionItem) => void;
  addCreator: (username: string) => void;

  clear: () => void;

  hasHydrated: boolean;
  hydrate: () => void;
}

// One more is kept than shown, as the open page's own item is left out
const withRecent = (recentItems: RecentItem[], recent: RecentItem) =>
  [recent, ...recentItems.filter((other) => recentItemKey(other) !== recentItemKey(recent))].slice(
    0,
    RECENT_ITEMS_SHOWN + 1
  );

// The movies, shows, collections and creators opened last in this browser, shown by the empty search bar
export const useRecentItemsStore = create<RecentItemsStore>()(
  persist(
    (set) => ({
      recentItems: [],
      addMediaItem: ({ tmdb_id, library_title, edition, rating_key, type, title, year }) =>
        set((state) => ({
          recentItems: withRecent(state.recentItems, {
            kind: "media",
            item: { tmdb_id, library_title, edition, rating_key, type, title, year },
          }),
        })),
      addCollection: ({ rating_key, index, title, child_count, library_title }) =>
        set((state) => ({
          recentItems: withRecent(state.recentItems, {
            kind: "collection",
            collection: { rating_key, index, title, child_count, library_title },
          }),
        })),
      addCreator: (username) =>
        set((state) => ({ recentItems: withRecent(state.recentItems, { kind: "creator", username }) })),

      clear: () => set({ recentItems: [] }),

      hasHydrated: false,
      hydrate: () => set({ hasHydrated: true }),
    }),
    {
      name: "RecentItems",
      storage: GlobalStore,
      partialize: (state) => ({
        recentItems: state.recentItems,
      }),
      onRehydrateStorage: () => (state) => {
        state?.hydrate();
      },
    }
  )
);
