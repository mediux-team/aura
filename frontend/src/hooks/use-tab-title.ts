import { makePlural } from "@/helper/make_plural";
import { create } from "zustand";

import { useEffect } from "react";
import { useLocation } from "react-router";

import { useCollectionStore } from "@/lib/stores/global-store-collection-store";
import { useMediaStore } from "@/lib/stores/global-store-media-store";
import { useQueueWaitingStore } from "@/lib/stores/global-store-queue-waiting";

// What each page is called in the browser tab, by the first part of its address
const PAGE_NAMES: Record<string, string> = {
  "app-loading": "Starting",
  "change-log": "Change Log",
  "collection-item": "Collection",
  collections: "Collections",
  creator: "Creator",
  "download-queue": "Download Queue",
  jobs: "Jobs",
  login: "Login",
  logs: "Logs",
  "media-item": "Media Item",
  "media-items": "Media Items",
  "new-sets": "New Sets",
  onboarding: "Setup",
  "recommended-sets": "Recommended Sets",
  sandbox: "Test Sandbox",
  "saved-items": "Saved Items",
  sets: "Set",
  settings: "Settings",
  statistics: "Statistics",
};

// The live updates stop while the tab is in the background, so the downloads left are asked for instead
const BACKGROUND_CHECK_MS = 15_000;

// The name of what a page shows, when only the page knows it
const useTabNameStore = create<{ name: string }>()(() => ({ name: "" }));

// useTabName names the browser tab after what the page shows
export function useTabName(name = "") {
  useEffect(() => {
    useTabNameStore.setState({ name });
    return () => useTabNameStore.setState({ name: "" });
  }, [name]);
}

// useTabTitle keeps the browser tab's title on the page that's open, after the downloads left while there are any
export function useTabTitle(serverName = "") {
  const { pathname } = useLocation();
  const [, page, param] = pathname.split("/");

  const tabName = useTabNameStore((state) => state.name);
  const itemName = useMediaStore(({ mediaItem: item }) =>
    item?.title ? item.title + (item.year ? ` (${item.year})` : "") : ""
  );
  const collectionName = useCollectionStore((state) => state.collectionItem?.title);
  const downloadsLeft = useQueueWaitingStore((state) => state.leftCount);

  const shown: Record<string, string | undefined> = {
    "media-item": itemName,
    "collection-item": collectionName,
    creator: decodeName(param),
    sets: tabName,
  };
  const name = shown[page] || PAGE_NAMES[page] || "Page Not Found";
  // The Dashboard shows your server's name
  const isHome = !page || page === "dashboard";
  const homeTitle = serverName ? `aura | ${serverName}` : "aura";
  const pageTitle = isHome ? homeTitle : `${name} | aura`;
  const downloads = `${downloadsLeft} ${makePlural(downloadsLeft, "download")} left`;
  const title = downloadsLeft > 0 ? `${downloads} | ${pageTitle}` : pageTitle;

  useEffect(() => {
    document.title = title;
  }, [title]);

  const downloading = downloadsLeft > 0;
  useEffect(() => {
    if (!downloading) return;
    const timer = setInterval(() => {
      if (document.hidden) void useQueueWaitingStore.getState().refreshWaitingCount();
    }, BACKGROUND_CHECK_MS);
    return () => clearInterval(timer);
  }, [downloading]);
}

// The name in an address, or as it is when it can't be decoded
const decodeName = (name = "") => {
  try {
    return decodeURIComponent(name);
  } catch {
    return name;
  }
};
