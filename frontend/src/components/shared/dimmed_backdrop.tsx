import { useEffect } from "react";

import { usePageBackdropStore } from "@/lib/stores/global-store-page-backdrop";

// DimmedBackground shows the backdrop behind the page while the page is open, see PageBackdrop
export function DimmedBackground({ backdropURL }: { backdropURL: string }) {
  useEffect(() => usePageBackdropStore.setState({ backdropURL }), [backdropURL]);

  // Only when the page closes, so changing images fades from one to the other
  useEffect(() => () => usePageBackdropStore.setState({ backdropURL: null }), []);

  return null;
}
