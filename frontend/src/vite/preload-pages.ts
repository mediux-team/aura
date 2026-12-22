import type { createBrowserRouter } from "react-router";

// How long a page has been open before the others load, so its own images go first
const WAIT = 2000;

// No items to open from these
const SKIPPED = ["/", "/login", "/onboarding", "/app-loading"];

// preloadPages loads the code of the Media Item and Collection pages in the background,
// so the first poster you open doesn't wait for it
export function preloadPages(router: ReturnType<typeof createBrowserRouter>) {
  let timer: ReturnType<typeof setTimeout> | undefined;

  const load = () => {
    unsubscribe();
    // A page that fails here is loaded again when it's opened
    import("@/app/media-item/page").catch(() => {});
    import("@/app/collection-item/page").catch(() => {});
  };

  const unsubscribe = router.subscribe(({ initialized, location, navigation }) => {
    clearTimeout(timer);
    if (!initialized || navigation.state !== "idle" || SKIPPED.includes(location.pathname)) return;
    timer = setTimeout(load, WAIT);
  });
}
