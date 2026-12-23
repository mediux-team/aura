import { useSyncExternalStore } from "react";

// Whether the screen matches a media query, like "(min-width: 1024px)", kept up to date as it changes
export function useMediaQuery(query: string): boolean {
  return useSyncExternalStore(
    (onChange) => {
      const list = window.matchMedia(query);
      list.addEventListener("change", onChange);
      return () => list.removeEventListener("change", onChange);
    },
    () => window.matchMedia(query).matches,
    () => false
  );
}

// usePhone is whether the screen is as narrow as a phone, where windows and menus open from the bottom
export const usePhone = () => useMediaQuery("(max-width: 639px)");
