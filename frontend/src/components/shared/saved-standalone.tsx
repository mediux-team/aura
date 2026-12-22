import { formatImageTypeLabel } from "@/helper/format-image-type";
import { makePlural } from "@/helper/make_plural";
import { DeleteSavedAssets, GetSavedAssets, SetSavedAssetsAutoDownload } from "@/services/database/saved-assets";
import { CloudOff, Delete, MoreHorizontal, RefreshCcw, RefreshCwOff, Trash2, TriangleAlert } from "lucide-react";
import { toast } from "sonner";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { AssetImage } from "@/components/shared/asset-image";
import { CustomPagination } from "@/components/shared/custom-pagination";
import {
  ConfirmDestructiveDialog,
  ConfirmDestructiveDialogActionButton,
} from "@/components/shared/dialog-destructive-action";
import { ErrorMessage } from "@/components/shared/error-message";
import { FilterSavedStandalone } from "@/components/shared/filter-saved-standalone";
import { ITEM_CARD_GRID, ItemCard } from "@/components/shared/item-card";
import { ItemCardSkeletonGrid } from "@/components/shared/page-skeletons";
import { ResponsiveGrid } from "@/components/shared/responsive-grid";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";

import { cn } from "@/lib/cn";
import { useMediaStore } from "@/lib/stores/global-store-media-store";
import { useSearchQueryStore } from "@/lib/stores/global-store-search-query";
import { useSavedStandalonePageStore } from "@/lib/stores/page-store-saved-standalone";

import { searchItems } from "@/hooks/search-query";

import type { APIResponse } from "@/types/api/api-response";
import type { SavedAsset } from "@/types/media-and-posters/standalone";

// An item's saved standalone images
interface SavedStandaloneItem {
  key: string;
  assets: SavedAsset[];
}

const typeOrder = [
  "poster",
  "backdrop",
  "logo",
  "square_art",
  "thumb",
  "season_poster",
  "season_backdrop",
  "titlecard",
];

const assetLabel = (asset: SavedAsset) =>
  formatImageTypeLabel({
    image_type: asset.type,
    season_number: asset.season_number,
    episode_number: asset.episode_number,
  });

// Auto Download is on for an item when any of its images has it
const hasAutoDownload = (item: SavedStandaloneItem) => item.assets.some((asset) => asset.auto_download);

// When the item's images were last downloaded, empty when they never were
const lastDownloadedOf = (item: SavedStandaloneItem) =>
  item.assets.reduce(
    (latest, asset) =>
      !asset.last_downloaded.startsWith("0001") && asset.last_downloaded > latest ? asset.last_downloaded : latest,
    ""
  );

// The Saved Items tab for standalone images, one card per item
export function SavedStandalone() {
  const [assets, setAssets] = useState<SavedAsset[] | null>(null);
  const [error, setError] = useState<APIResponse<unknown> | null>(null);

  const load = useCallback(async () => {
    const response = await GetSavedAssets();
    if (response.status === "error") {
      setError(response);
      return;
    }
    setError(null);
    setAssets(response.data?.assets ?? []);
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const items = useMemo(() => {
    const byItem = new Map<string, SavedAsset[]>();
    for (const asset of assets ?? []) {
      const key = [asset.tmdb_id, asset.library_title, asset.edition].join("|");
      byItem.set(key, [...(byItem.get(key) ?? []), asset]);
    }
    return [...byItem.entries()].map(([key, list]) => ({
      key,
      assets: list.sort((a, b) => typeOrder.indexOf(a.type) - typeOrder.indexOf(b.type)),
    }));
  }, [assets]);

  const { searchQuery } = useSearchQueryStore();
  const {
    sortOption,
    sortOrder,
    currentPage,
    setCurrentPage,
    itemsPerPage,
    filteredLibraries,
    filteredTypes,
    filterAutoDownload,
    filterOnServer,
    filteredCreators,
  } = useSavedStandalonePageStore();

  // A new search goes back to the first page
  const previousSearch = useRef(searchQuery);
  useEffect(() => {
    if (searchQuery === previousSearch.current) return;
    previousSearch.current = searchQuery;
    setCurrentPage(1);
  }, [searchQuery, setCurrentPage]);

  const libraries = useMemo(() => [...new Set((assets ?? []).map((asset) => asset.library_title))], [assets]);
  const creators = useMemo(() => [...new Set((assets ?? []).map((asset) => asset.creator).filter(Boolean))], [assets]);

  // The items after the filters and search, sorted
  const shown = useMemo(() => {
    const filtered = items.filter(
      (item) =>
        (filteredLibraries.length === 0 || filteredLibraries.includes(item.assets[0].library_title)) &&
        (filteredTypes.length === 0 || item.assets.some((asset) => filteredTypes.includes(asset.type))) &&
        (filterAutoDownload === "" || hasAutoDownload(item) === (filterAutoDownload === "on")) &&
        (filterOnServer === "" || !!item.assets[0].media_item === (filterOnServer === "true")) &&
        (filteredCreators.length === 0 || item.assets.some((asset) => filteredCreators.includes(asset.creator)))
    );
    const searched = searchItems(filtered, searchQuery, {
      getTitle: (item) => item.assets[0].item_title,
      getLibraryTitle: (item) => item.assets[0].library_title,
      getYear: (item) => item.assets[0].item_year,
      getID: (item) => item.assets[0].tmdb_id,
    });
    const compare = (a: SavedStandaloneItem, b: SavedStandaloneItem) => {
      const [first, second] = [a.assets[0], b.assets[0]];
      const byTitle = first.item_title.localeCompare(second.item_title);
      if (sortOption === "year") return first.item_year - second.item_year || byTitle;
      if (sortOption === "library") return first.library_title.localeCompare(second.library_title) || byTitle;
      if (sortOption === "date_downloaded") return lastDownloadedOf(a).localeCompare(lastDownloadedOf(b)) || byTitle;
      return byTitle;
    };
    return [...searched].sort((a, b) => (sortOrder === "desc" ? compare(b, a) : compare(a, b)));
  }, [
    items,
    searchQuery,
    sortOption,
    sortOrder,
    filteredLibraries,
    filteredTypes,
    filterAutoDownload,
    filterOnServer,
    filteredCreators,
  ]);

  const totalPages = Math.max(1, Math.ceil(shown.length / itemsPerPage));
  const page = Math.min(currentPage, totalPages);
  const paginated = shown.slice((page - 1) * itemsPerPage, page * itemsPerPage);

  const setAutoDownload = async (item: SavedStandaloneItem, on: boolean) => {
    const rows = item.assets.map((asset) => asset.row_id);
    const response = await SetSavedAssetsAutoDownload(rows, on);
    if (response.status === "error") {
      toast.error(response.error?.message || "Couldn't change Auto Download");
      return;
    }
    setAssets((current) =>
      (current ?? []).map((asset) => (rows.includes(asset.row_id) ? { ...asset, auto_download: on } : asset))
    );
  };

  const remove = async (item: SavedStandaloneItem) => {
    const rows = item.assets.map((asset) => asset.row_id);
    const response = await DeleteSavedAssets(rows);
    if (response.status === "error") {
      toast.error(response.error?.message || "Couldn't delete the standalone images");
      return;
    }
    toast.success(`Deleted the standalone images saved for "${item.assets[0].item_title}"`);
    setAssets((current) => (current ?? []).filter((asset) => !rows.includes(asset.row_id)));
  };

  // Bulk Edit picks items to change at once
  const [bulkEditMode, setBulkEditMode] = useState(false);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [bulkAction, setBulkAction] = useState<"auto_download_off" | "delete" | "">("");
  const [bulkRunning, setBulkRunning] = useState(false);
  const picked = items.filter((item) => selected.has(item.key));
  const pickedRows = picked.flatMap((item) => item.assets.map((asset) => asset.row_id));
  const pickedLabel = `${picked.length} ${makePlural(picked.length, "item")}`;
  const toggleBulkEdit = () => {
    setSelected(new Set());
    setBulkAction("");
    setBulkEditMode(!bulkEditMode);
  };
  const selectItems = (list: SavedStandaloneItem[], on: boolean) =>
    setSelected((prev) => {
      const next = new Set(prev);
      for (const item of list) {
        if (on) next.add(item.key);
        else next.delete(item.key);
      }
      return next;
    });
  const turnOffSelected = async () => {
    setBulkRunning(true);
    const response = await SetSavedAssetsAutoDownload(pickedRows, false);
    setBulkRunning(false);
    if (response.status === "error") {
      toast.error(response.error?.message || "Couldn't change Auto Download");
      return;
    }
    toast.success(`Auto Download is off for the standalone images of ${pickedLabel}`);
    setAssets((current) =>
      (current ?? []).map((asset) => (pickedRows.includes(asset.row_id) ? { ...asset, auto_download: false } : asset))
    );
    setSelected(new Set());
  };
  const removeSelected = async () => {
    const response = await DeleteSavedAssets(pickedRows);
    if (response.status === "error") {
      toast.error(response.error?.message || "Couldn't delete the standalone images");
      return;
    }
    toast.success(`Deleted the standalone images saved for ${pickedLabel}`);
    setAssets((current) => (current ?? []).filter((asset) => !pickedRows.includes(asset.row_id)));
    toggleBulkEdit();
  };

  if (error) return <ErrorMessage error={error} />;
  if (!assets) return <ItemCardSkeletonGrid />;
  if (items.length === 0) {
    return (
      <p className="py-10 text-center text-sm text-muted-foreground">
        No standalone images saved yet. Download one from a movie or show's Standalone images.
      </p>
    );
  }

  return (
    <>
      <div className="mb-2 flex w-full items-center justify-between gap-2">
        <FilterSavedStandalone libraries={libraries} creators={creators} />
        <Button
          variant={bulkEditMode ? "destructive" : "secondary"}
          onClick={toggleBulkEdit}
          className={cn(
            "flex cursor-pointer items-center gap-1 text-xs sm:text-sm",
            bulkEditMode ? "border-red-600" : "border border-1 border-yellow-500 hover:bg-yellow-800"
          )}
        >
          {bulkEditMode ? "Cancel Bulk Edit" : "Bulk Edit"}
        </Button>
      </div>
      <Separator className="my-4 mt-0 w-full" />

      {/* Selects the items on this page, picks on other pages are kept */}
      {bulkEditMode && paginated.length > 0 && (
        <div className="mb-4 flex items-center">
          <Checkbox
            id="select-all-standalone"
            className="mr-2"
            checked={paginated.every((item) => selected.has(item.key))}
            onCheckedChange={(checked) => selectItems(paginated, checked === true)}
          />
          <Label htmlFor="select-all-standalone" className="ml-1">
            Select All on Page
          </Label>
        </div>
      )}

      {shown.length === 0 ? (
        <p className="mt-6 text-center text-muted-foreground">
          No standalone images{searchQuery ? ` matching "${searchQuery}"` : ""} with these filters
        </p>
      ) : (
        <ResponsiveGrid size="regular" className={ITEM_CARD_GRID}>
          {paginated.map((item) => (
            <SavedStandaloneCard
              key={item.key}
              item={item}
              onAutoDownload={(on) => void setAutoDownload(item, on)}
              onDelete={() => void remove(item)}
              selected={bulkEditMode ? selected.has(item.key) : undefined}
              onSelect={bulkEditMode ? () => selectItems([item], !selected.has(item.key)) : undefined}
            />
          ))}
        </ResponsiveGrid>
      )}

      <CustomPagination
        currentPage={page}
        totalPages={totalPages}
        setCurrentPage={setCurrentPage}
        scrollToTop={true}
        filterItemsLength={shown.length}
        itemsPerPage={itemsPerPage}
      />

      {/* Bulk Edit: the action for the picked items */}
      {bulkEditMode && (
        <div className="pointer-events-none sticky bottom-4 z-101 mt-2 flex w-full justify-center">
          <div className="pointer-events-auto flex items-center gap-2 rounded-full border bg-background/95 px-2 py-1.5 shadow-lg backdrop-blur-md">
            <Badge variant="secondary" className="shrink-0 rounded-full px-2.5 py-1 text-xs font-medium tabular-nums">
              {picked.length} selected
            </Badge>
            <Separator orientation="vertical" className="h-5" />
            <Select value={bulkAction} onValueChange={(value) => setBulkAction(value as typeof bulkAction)}>
              <SelectTrigger className="h-8 w-auto min-w-[150px] rounded-full border-0 text-xs shadow-none focus-visible:ring-1">
                <SelectValue placeholder="Choose an action" />
              </SelectTrigger>
              <SelectContent className="z-102">
                <SelectGroup>
                  <SelectLabel>Autodownload</SelectLabel>
                  <SelectItem value="auto_download_off">Disable Autodownload</SelectItem>
                </SelectGroup>
                <SelectSeparator />
                <SelectGroup>
                  <SelectLabel>Danger Zone</SelectLabel>
                  <SelectItem
                    value="delete"
                    className="text-destructive focus:bg-destructive/20 focus:text-destructive"
                  >
                    Delete Selected Images
                  </SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
            {bulkAction === "auto_download_off" && (
              <Button
                size="icon"
                aria-label="Disable Autodownload"
                className="h-8 w-8 shrink-0 cursor-pointer rounded-full"
                disabled={picked.length === 0 || bulkRunning}
                onClick={() => void turnOffSelected()}
              >
                <CloudOff className="h-4 w-4" />
              </Button>
            )}
            {bulkAction === "delete" && (
              <ConfirmDestructiveDialogActionButton
                onConfirm={removeSelected}
                title="Delete the standalone images?"
                description={`You are about to delete the standalone images saved for ${pickedLabel}. They stay on your media server, but aura stops keeping them up to date, and your sets can use their spots again. This can't be undone.`}
                confirmText={`Yes, delete for ${pickedLabel}`}
                cancelText="Cancel"
                variant="destructive"
                disabled={picked.length === 0}
                className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full p-0 text-white"
              >
                <Trash2 className="h-4 w-4" />
              </ConfirmDestructiveDialogActionButton>
            )}
          </div>
        </div>
      )}
    </>
  );
}

function SavedStandaloneCard({
  item,
  onAutoDownload,
  onDelete,
  selected,
  onSelect,
}: {
  item: SavedStandaloneItem;
  onAutoDownload: (on: boolean) => void;
  onDelete: () => void;
  selected?: boolean;
  onSelect?: () => void; // Set in Bulk Edit
}) {
  const { setMediaItem } = useMediaStore();
  const [isDeleteOpen, setIsDeleteOpen] = useState(false);
  const first = item.assets[0];
  const mediaItem = first.media_item;
  const autoDownload = hasAutoDownload(item);
  const removed = item.assets.filter((asset) => asset.removed);
  const lastDownloaded = lastDownloadedOf(item);
  // Each creator's images, by creator
  const creators = [...new Set(item.assets.map((asset) => asset.creator))];

  return (
    <ItemCard
      poster={
        mediaItem ? (
          <AssetImage image={mediaItem} imageType="item" className="w-full" frame={false} />
        ) : (
          <AssetImage image={first} imageType="mediux" className="w-full" frame={false} />
        )
      }
      title={first.item_title}
      titleHref={mediaItem ? "/media-item/" : undefined}
      onTitleClick={mediaItem ? () => setMediaItem(mediaItem) : undefined}
      details={[first.item_year ? String(first.item_year) : "", first.library_title, first.edition].filter(Boolean)}
      menu={
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="icon"
              aria-label="Actions"
              className="h-8 w-8 cursor-pointer hover:bg-muted/50 focus:bg-muted/50"
            >
              <MoreHorizontal />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem className="cursor-pointer" onClick={() => onAutoDownload(!autoDownload)}>
              {autoDownload ? <RefreshCwOff className="ml-2" /> : <RefreshCcw className="ml-2" />}
              {autoDownload ? "Turn Auto Download Off" : "Turn Auto Download On"}
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setIsDeleteOpen(true)} className="text-destructive cursor-pointer">
              <Delete className="ml-2" />
              Delete
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      }
      icons={[
        autoDownload
          ? {
              key: "auto-download",
              icon: RefreshCcw,
              tone: "green" as const,
              label: "Auto Download is on, the images are checked for updates on your Auto Download schedule",
            }
          : {
              key: "auto-download",
              icon: RefreshCwOff,
              tone: "muted" as const,
              label: "Auto Download is off, turn it on from the menu",
            },
        ...(removed.length > 0
          ? [
              {
                key: "removed",
                icon: TriangleAlert,
                tone: "amber" as const,
                label: `Removed from MediUX: ${removed.map(assetLabel).join(", ")}. The applied ${makePlural(removed.length, "image")} ${removed.length === 1 ? "stays" : "stay"} on your media server.`,
              },
            ]
          : []),
      ]}
      sets={creators.map((creator) => ({
        key: creator,
        creator,
        types: item.assets.filter((asset) => asset.creator === creator).map(assetLabel),
      }))}
      downloaded={lastDownloaded || undefined}
      selected={selected}
      onSelect={onSelect}
    >
      <ConfirmDestructiveDialog
        open={isDeleteOpen}
        onOpenChange={setIsDeleteOpen}
        onConfirm={onDelete}
        title={`Delete the standalone images for "${first.item_title}"?`}
        description="They stay on your media server, but aura stops keeping them up to date, and your sets can use their spots again."
        confirmText="Delete"
      />
    </ItemCard>
  );
}
