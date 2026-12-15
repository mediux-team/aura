import { formatDateAndTime } from "@/helper/format-date-last-updates";
import { formatImageTypeLabel } from "@/helper/format-image-type";
import { makePlural } from "@/helper/make_plural";
import { DeleteSavedAssets, GetSavedAssets, SetSavedAssetsAutoDownload } from "@/services/database/saved-assets";
import { Delete, MoreHorizontal, RefreshCcw, RefreshCwOff, TriangleAlert } from "lucide-react";
import { toast } from "sonner";

import { useCallback, useEffect, useMemo, useState } from "react";

import { AssetImage } from "@/components/shared/asset-image";
import { ConfirmDestructiveDialog } from "@/components/shared/dialog-destructive-action";
import { ErrorMessage } from "@/components/shared/error-message";
import { ITEM_CARD_GRID, ItemCard } from "@/components/shared/item-card";
import Loader from "@/components/shared/loader";
import { ResponsiveGrid } from "@/components/shared/responsive-grid";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

import { useMediaStore } from "@/lib/stores/global-store-media-store";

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
    return [...byItem.entries()]
      .map(([key, list]) => ({
        key,
        assets: list.sort((a, b) => typeOrder.indexOf(a.type) - typeOrder.indexOf(b.type)),
      }))
      .sort((a, b) => a.assets[0].item_title.localeCompare(b.assets[0].item_title));
  }, [assets]);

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

  if (error) return <ErrorMessage error={error} />;
  if (!assets) return <Loader message="Loading saved standalone images..." />;
  if (items.length === 0) {
    return (
      <p className="py-10 text-center text-sm text-muted-foreground">
        No standalone images saved yet. Download one from a movie or show&apos;s Standalone images.
      </p>
    );
  }

  return (
    <ResponsiveGrid size="regular" className={ITEM_CARD_GRID}>
      {items.map((item) => (
        <SavedStandaloneCard
          key={item.key}
          item={item}
          onAutoDownload={(on) => void setAutoDownload(item, on)}
          onDelete={() => void remove(item)}
        />
      ))}
    </ResponsiveGrid>
  );
}

function SavedStandaloneCard({
  item,
  onAutoDownload,
  onDelete,
}: {
  item: SavedStandaloneItem;
  onAutoDownload: (on: boolean) => void;
  onDelete: () => void;
}) {
  const { setMediaItem } = useMediaStore();
  const [isDeleteOpen, setIsDeleteOpen] = useState(false);
  const first = item.assets[0];
  const mediaItem = first.media_item;
  const autoDownload = item.assets.some((asset) => asset.auto_download);
  const removed = item.assets.filter((asset) => asset.removed);
  const lastDownloaded = item.assets.reduce(
    (latest, asset) =>
      !asset.last_downloaded.startsWith("0001") && asset.last_downloaded > latest ? asset.last_downloaded : latest,
    ""
  );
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
        setID: "Standalone",
      }))}
      info={lastDownloaded ? [`Downloaded ${formatDateAndTime(lastDownloaded)}`] : []}
      types={item.assets.map(assetLabel)}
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
