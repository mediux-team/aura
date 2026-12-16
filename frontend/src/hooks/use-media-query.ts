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
