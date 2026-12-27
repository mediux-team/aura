import { changedSetImages } from "@/helper/changed-images";
import { formatDateAndTime } from "@/helper/format-date-last-updates";
import { ArrowBigUpDash, CloudDownload, Edit, Loader, MoreHorizontal, RefreshCcw, Trash2 } from "lucide-react";
import { toast } from "sonner";

import { useMemo, useState } from "react";
import { Link } from "react-router";

import { AssetImage } from "@/components/shared/asset-image";
import { ChangedImagesDialog, ChangedImagesMenuItems, changedImagesIcon } from "@/components/shared/changed-images";
import { ItemCardIcons, ItemCardSetLine } from "@/components/shared/item-card";
import { savedSetIcons } from "@/components/shared/saved-sets-cards";
import {
  type EditSet,
  SavedSetDeleteModal,
  SavedSetEditModal,
  onCloseSavedSetsEditDeleteModals,
  refreshPosterSet,
  savedSetLines,
  savedSetsConfirmDelete,
  savedSetsConfirmEdit,
  upgradeSavedItem,
} from "@/components/shared/saved-sets-shared";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { TableCell, TableRow } from "@/components/ui/table";

import { cn } from "@/lib/cn";
import { useMediaStore } from "@/lib/stores/global-store-media-store";
import { useUserPreferencesStore } from "@/lib/stores/global-user-preferences";

import type { APIResponse } from "@/types/api/api-response";
import type { DBSavedItem } from "@/types/database/db-poster-set";
import type { ChangedImagesAction } from "@/types/media-and-posters/changed-image";
import type { IncludedItem, SetRef } from "@/types/media-and-posters/sets";

const SavedSetsTableRow: React.FC<{
  savedSet: DBSavedItem;
  onUpdate: () => void;
  handleRecheckItem: (title: string, item: DBSavedItem) => void;
  handleRedownloadItem: (item: DBSavedItem) => void;
  handleChangedImages: (action: ChangedImagesAction, item: DBSavedItem) => void;
  bulkEditMode: boolean;
  bulkEditSelectedItems: Set<string>;
  setBulkEditSelectedItems: React.Dispatch<React.SetStateAction<Set<string>>>;
}> = ({
  savedSet,
  onUpdate,
  handleRecheckItem,
  handleRedownloadItem,
  handleChangedImages,
  bulkEditMode,
  bulkEditSelectedItems,
  setBulkEditSelectedItems,
}) => {
  // Normalize poster_sets so we never crash on undefined
  const posterSets = useMemo(() => savedSet.poster_sets ?? [], [savedSet.poster_sets]);
  const normalizedSavedSet = useMemo(() => ({ ...savedSet, poster_sets: posterSets }), [savedSet, posterSets]);

  const [editSets, setEditSets] = useState<EditSet[]>([]);

  const [refreshedSets, setRefreshedSets] = useState<SetRef[]>([]);
  const [refreshedIncludedItems, setRefreshedIncludedItems] = useState<{ [tmdb_id: string]: IncludedItem }>({});

  // State to track Modal visibility
  const [isEditModalOpen, setIsEditModalOpen] = useState(false);
  const [isDeleteModalOpen, setIsDeleteModalOpen] = useState(false);
  const [isCompareOpen, setIsCompareOpen] = useState(false);

  // State to track any error messages during updates.
  const [updateError, setUpdateError] = useState<APIResponse<unknown> | null>(null);

  // State to prevent multiple simultaneous operations.
  const [isMounted, setIsMounted] = useState(false);

  // Access global stores
  const { setMediaItem } = useMediaStore();
  const autoUpgradeSets = useUserPreferencesStore((state) => state.autoUpgradeSets);

  // State to track if we are currently refreshing poster sets
  const [isRefreshing, setIsRefreshing] = useState(false);

  // Check if all sets are marked for deletion
  const allToDelete = editSets.every((set) => set.to_delete);

  // Compute last-downloaded safely
  const lastDownloadedLabel = useMemo(() => {
    if (!posterSets.length) return "Never";
    const latest = posterSets.reduce<number>((max, ps) => {
      const t = ps.last_downloaded ? new Date(ps.last_downloaded).getTime() : 0;
      return Math.max(max, Number.isFinite(t) ? t : 0);
    }, 0);
    if (!latest) return "Never";
    return formatDateAndTime(latest) || "Never";
  }, [posterSets]);

  const isSelected = bulkEditSelectedItems.has(
    `${normalizedSavedSet.media_item.tmdb_id}|||${normalizedSavedSet.media_item.library_title}`
  );
  const rowCellClass = cn(
    "border-b border-white/10 py-2.5 transition-colors group-last:border-b-0",
    isSelected ? "bg-[var(--primary-dynamic)]/10" : "group-hover:bg-secondary/40"
  );
  const mediaItem = savedSet.media_item;
  const changedImages = savedSet.changed_images ?? [];

  return (
    <>
      <TableRow
        className={cn(
          "group relative border-none",
          bulkEditMode && "cursor-pointer select-none",
          isRefreshing && "cursor-wait"
        )}
        key={savedSet.media_item.tmdb_id}
        aria-selected={bulkEditMode ? isSelected : undefined}
        onClickCapture={(e) => {
          // In Bulk Edit a click on the row selects it, except in its menu and dialogs
          if (!bulkEditMode) return;
          const target = e.target as HTMLElement;
          if (target.closest("[data-row-menu]") || !e.currentTarget.contains(target)) return;
          e.preventDefault();
          e.stopPropagation();
          const key = `${savedSet.media_item.tmdb_id}|||${savedSet.media_item.library_title}`;
          setBulkEditSelectedItems((prev) => {
            const next = new Set(prev);
            if (next.has(key)) next.delete(key);
            else next.add(key);
            return next;
          });
        }}
      >
        <TableCell className={cn(rowCellClass, "rounded-l-xl pl-3")}></TableCell>
        <TableCell className={rowCellClass}>
          <div className="w-12 overflow-hidden rounded-md bg-secondary/40 shadow-md shadow-black/30 ring-1 ring-white/5">
            <AssetImage image={mediaItem} imageType="item" className="w-full" frame={false} />
          </div>
        </TableCell>
        <TableCell className={rowCellClass}>
          <div className="flex flex-col items-start gap-1.5">
            <Link
              to={"/media-item/"}
              className="font-semibold hover:text-[var(--primary-dynamic)]"
              onClick={() => setMediaItem(mediaItem)}
            >
              {mediaItem.title}
              {mediaItem.edition && (
                <span className="ml-1.5 font-normal text-muted-foreground">{mediaItem.edition}</span>
              )}
            </Link>
            <ItemCardIcons
              icons={[...savedSetIcons(posterSets, autoUpgradeSets), ...changedImagesIcon(changedImages)]}
            />
          </div>
        </TableCell>
        <TableCell className={cn(rowCellClass, "text-muted-foreground")}>{mediaItem.year}</TableCell>
        <TableCell className={cn(rowCellClass, "text-muted-foreground")}>{mediaItem.library_title}</TableCell>
        <TableCell className={cn(rowCellClass, "whitespace-nowrap text-muted-foreground")}>
          {lastDownloadedLabel}
        </TableCell>
        <TableCell className={cn(rowCellClass, "min-w-[220px] whitespace-normal")}>
          <div className="divide-y divide-white/15">
            {savedSetLines(normalizedSavedSet).map((set) => (
              <div key={set.key} className="py-1.5 first:pt-0 last:pb-0">
                {/* A long name is cut off, so it doesn't widen the column */}
                <ItemCardSetLine set={set} creatorClassName="max-w-40" />
              </div>
            ))}
          </div>
        </TableCell>

        {isRefreshing && (
          <div className="absolute inset-0 flex items-center justify-center bg-black/50 z-10">
            <Loader className="animate-spin h-8 w-8 text-primary" />
            <span className="ml-2 text-white">Refreshing sets...</span>
          </div>
        )}

        <TableCell data-row-menu className={cn(rowCellClass, "text-right", "rounded-r-xl pr-3")}>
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
              <DropdownMenuItem
                className="cursor-pointer"
                onClick={async () => {
                  await refreshPosterSet({
                    setEditSets,
                    savedSet: normalizedSavedSet,
                    setIsRefreshing,
                    setUpdateError,
                    setRefreshedSets,
                    setRefreshedIncludedItems,
                  });
                  setIsEditModalOpen(true);
                }}
              >
                <Edit className="ml-2" />
                {isRefreshing ? "Refreshing..." : "Edit"}
              </DropdownMenuItem>

              {savedSet.poster_sets.some((set) => set.auto_download || savedSet.media_item.type === "movie") && (
                <DropdownMenuItem
                  className="cursor-pointer"
                  onClick={() => {
                    handleRecheckItem(savedSet.media_item.title, savedSet);
                  }}
                >
                  <RefreshCcw className="ml-2 text-green-400" />
                  Force Autodownload Recheck
                </DropdownMenuItem>
              )}
              {changedImages.length > 0 && (
                <ChangedImagesMenuItems
                  onCompare={() => setIsCompareOpen(true)}
                  onAction={(action) => handleChangedImages(action, normalizedSavedSet)}
                />
              )}
              <DropdownMenuItem
                onClick={() => {
                  handleRedownloadItem(normalizedSavedSet);
                  toast.success("Redownload triggered", {
                    description: "The item has been queued for redownload. Check the download queue page for progress.",
                  });
                }}
                className="cursor-pointer"
              >
                <CloudDownload className="ml-2" />
                Redownload
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => upgradeSavedItem(normalizedSavedSet)} className="cursor-pointer">
                <ArrowBigUpDash className="ml-2 text-green-400" />
                Upgrade to Favorite Creators
              </DropdownMenuItem>
              <DropdownMenuItem onClick={() => setIsDeleteModalOpen(true)} className="text-destructive cursor-pointer">
                <Trash2 className="ml-2 text-destructive" />
                Delete
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </TableCell>
      </TableRow>

      {/* The changed images beside the saved ones */}
      {isCompareOpen && changedImages.length > 0 && (
        <ChangedImagesDialog
          item={mediaItem}
          images={changedSetImages(normalizedSavedSet)}
          onClose={() => setIsCompareOpen(false)}
          onAction={(action) => handleChangedImages(action, normalizedSavedSet)}
        />
      )}

      {/* Edit Modal */}
      <SavedSetEditModal
        open={isEditModalOpen}
        onClose={() =>
          onCloseSavedSetsEditDeleteModals({
            setIsEditModalOpen,
            setIsDeleteModalOpen,
            setUpdateError,
            setIsMounted,
          })
        }
        editSets={editSets}
        setEditSets={setEditSets}
        savedSet={normalizedSavedSet}
        allToDelete={allToDelete}
        updateError={updateError}
        refreshedSets={refreshedSets}
        refreshedIncludedItems={refreshedIncludedItems}
        confirmEdit={() =>
          savedSetsConfirmEdit({
            editSets,
            savedSet: normalizedSavedSet,
            onUpdate,
            isMounted,
            setIsMounted,
            setUpdateError,
            setIsEditModalOpen,
            setIsDeleteModalOpen,
            allToDelete,
          })
        }
      />

      {/* Delete Modal */}
      <SavedSetDeleteModal
        open={isDeleteModalOpen}
        onClose={() =>
          onCloseSavedSetsEditDeleteModals({
            setIsEditModalOpen,
            setIsDeleteModalOpen,
            setUpdateError,
            setIsMounted,
          })
        }
        title={savedSet.media_item.title}
        confirmDelete={() =>
          savedSetsConfirmDelete({
            savedSet,
            onUpdate,
            isMounted,
            setIsMounted,
            setUpdateError,
            setIsDeleteModalOpen,
          })
        }
      />
    </>
  );
};

export default SavedSetsTableRow;
