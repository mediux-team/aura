import { create } from "zustand";

// The colours of the glow behind a page
export interface GlowColors {
  background: string;
  left: string;
  bottom: string;
  darkMuted: string;
}

// The backdrop and glow behind the open page, shown by PageBackdrop so they can fade from one page to the next
interface PageBackdropStore {
  backdropURL: string | null; // Null when the page has no backdrop
  glow: GlowColors | null; // Null for the theme's own colours
}

export const usePageBackdropStore = create<PageBackdropStore>()(() => ({ backdropURL: null, glow: null }));
