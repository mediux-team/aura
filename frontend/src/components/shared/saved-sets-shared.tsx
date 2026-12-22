import { isImageAvailable } from "@/helper/download-modal/image-availability";
import { setRefsToFormItems } from "@/helper/download-modal/set-to-form-item";
import { formatImageTypeLabel } from "@/helper/format-image-type";
import { mediuxSetURL, useMediuxSiteLink } from "@/helper/mediux-links";
import { setPageHref } from "@/helper/set-page-href";
import { DeleteItemFromDB } from "@/services/database/delete";
import { UpdateItemInDB } from "@/services/database/update";
import { UpgradeSavedSets } from "@/services/downloads/favorite-creators";
import { GetMediaItemDetails } from "@/services/mediaserver/get-media-item-details";
import { GetSetByID } from "@/services/mediux/get-set-by-id";
import { Check, Clock, Download, Trash2, User } from "lucide-react";
import { toast } from "sonner";

import React from "react";
import { Link } from "react-router";

import { AssetImage } from "@/components/shared/asset-image";
import DownloadModal from "@/components/shared/download-modal";
import { ErrorMessage } from "@/components/shared/error-message";
import { FavoriteRankBadge } from "@/components/shared/favorite-rank-badge";
import { ItemCardChips, type ItemCardSet, ItemCardSetLine, SELECTED_TYPE_LABELS } from "@/components/shared/item-card";
import { SEASON_IMAGE_TYPES } from "@/components/shared/set-images";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Switch } from "@/components/ui/switch";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

import { cn } from "@/lib/cn";
import { log } from "@/lib/logger";

import type { APIResponse } from "@/types/api/api-response";
import type { DBPosterSetDetail, DBSavedItem } from "@/types/database/db-poster-set";
import type { IncludedItem, SetRef } from "@/types/media-and-posters/sets";

const futureTypeHint = "Future type — this set has no matching image for this item yet.";

export function savedSetLines({ media_item, poster_sets }: DBSavedItem): ItemCardSet[] {
  return poster_sets.map((set) => {
    // Selected types the set has an image for now, and the future ones
    const selected = SELECTED_TYPE_LABELS.filter(([type]) => set.selected_types?.[type]);
    const isAvailable = ([type]: (typeof selected)[number]) =>
      set.images?.some((image) => isImageAvailable(image, type, media_item));
    return {
      key: set.id,
      creator: set.creator,
      setID: set.id,
      title: set.title,
      types: selected.filter(isAvailable).map(([, label]) => label),
      futureTypes: selected.filter((entry) => !isAvailable(entry)).map(([, label]) => label),
      href: setPageHref({
        id: set.id,
        type: set.type,
        libraryTitle: media_item.library_title,
        tmdbID: media_item.tmdb_id,
        edition: media_item.edition,
      }),
    };
  });
}

export const refreshPosterSet = async ({
  setEditSets,
  savedSet,
  setIsRefreshing,
  setUpdateError,
  setRefreshedSets,
  setRefreshedIncludedItems,
}: {
  setEditSets: React.Dispatch<React.SetStateAction<EditSet[]>>;
  savedSet: DBSavedItem;
  setIsRefreshing: (v: boolean) => void;
  setUpdateError: (v: APIResponse<unknown> | null) => void;
  setRefreshedSets: React.Dispatch<React.SetStateAction<SetRef[]>>;
  setRefreshedIncludedItems: React.Dispatch<React.SetStateAction<{ [tmdb_id: string]: IncludedItem }>>;
}) => {
  try {
    setIsRefreshing(true);
    // Start each edit with the saved selections, including any future types.
    setEditSets(savedSet.poster_sets.map((set) => ({ ...set, previousDateUpdated: set.date_updated })));
    setRefreshedSets([]);
    setRefreshedIncludedItems({});

    // Track if any requests failed
    let hasError = false;
    let errorResponse: APIResponse<unknown> | null = null;

    await Promise.all(
      savedSet.poster_sets.map(async (set) => {
        if (set.id === "ignore") {
          return;
        }

        // Update the media item in the backend store by calling fetchMediaServerItemContent
        const resp = await GetMediaItemDetails(
          savedSet.media_item.title,
          savedSet.media_item.rating_key,
          savedSet.media_item.library_title
        );

        if (!resp || resp.status === "error") {
          log("ERROR", "Saved Sets Shared", "refreshPosterSet", resp?.error?.message || "Unknown error");
          // Store the first error we encounter
          if (!hasError) {
            hasError = true;
            errorResponse = resp;
          }
          return;
        }

        const response = await GetSetByID(
          savedSet.media_item.library_title,
          savedSet.media_item.tmdb_id,
          set.id,
          set.type,
          savedSet.media_item.edition
        );

        if (!response || response.status === "error") {
          log("ERROR", "Saved Sets Shared", "refreshPosterSet", response?.error?.message || "Unknown error");
          // Store the first error we encounter
          if (!hasError) {
            hasError = true;
            errorResponse = response;
          }
          return;
        }
        if (!response.data) {
          log("ERROR", "Saved Sets Shared", "refreshPosterSet", "No PosterSet found in response:", response);
          return;
        }

        const data = response.data;

        // Update refreshed sets and included items
        setRefreshedSets((prev) => {
          // Avoid duplicates
          if (prev.find((s) => s.id === data.set.id)) {
            return prev;
          }
          return [...prev, data.set];
        });
        setRefreshedIncludedItems((prev) => ({
          // Avoid duplicates
          ...prev,
          ...data.included_items,
        }));

        setEditSets((prev) =>
          prev.map((item) =>
            item.id === set.id
              ? {
                  ...item,
                  date_updated: data.set.date_updated,
                }
              : item
          )
        );
      })
    );

    // Update error state based on API calls results
    if (hasError) {
      setUpdateError(errorResponse);
    } else {
      setUpdateError(null);
    }
  } catch {
    // Handle unexpected errors
    setUpdateError({
      status: "error",
      error: {
        message: "Unexpected error refreshing poster sets",
        help: "Please try again later",
        function: "refreshPosterSet",
        line_number: 0,
      },
    });
  } finally {
    setIsRefreshing(false);
  }
};

export const renderTypeBadges = (savedSet: DBSavedItem) => {
  // A Download Queue entry with only collection images has no sets
  const badges: React.ReactNode[] = [];
  for (const [type, label] of SELECTED_TYPE_LABELS) {
    if ((savedSet.poster_sets ?? []).some((ps) => ps.selected_types?.[type] === true)) {
      badges.push(
        <Badge key={type} className="bg-primary text-primary-foreground">
          {label}
        </Badge>
      );
    }
  }

  // A Download Queue entry's collection images
  for (const image of savedSet.collection_images?.images ?? []) {
    badges.push(
      <Badge key={image.type} className="bg-primary text-primary-foreground">
        {formatImageTypeLabel({ image_type: image.type })}
      </Badge>
    );
  }
  return badges;
};

export const handleStopIgnoring = async (
  savedSet: DBSavedItem,
  onUpdate: () => void,
  unignoreLoading: boolean,
  setUnignoreLoading: (v: boolean) => void,
  setUpdateError: (v: APIResponse<unknown> | null) => void
) => {
  if (unignoreLoading) return;
  setUnignoreLoading(true);
  const resp = await DeleteItemFromDB(savedSet);
  if (!resp || resp.status === "error") {
    log("ERROR", "Saved Sets Shared", "handleStopIgnoring", resp?.error?.message || "Unknown error");
    setUpdateError(resp);
    setUnignoreLoading(false);
    return;
  }
  setUpdateError(null);
  onUpdate();
  setUnignoreLoading(false);
};

export const onCloseSavedSetsEditDeleteModals = ({
  setIsEditModalOpen,
  setIsDeleteModalOpen,
  setUpdateError,
  setIsMounted,
}: {
  setIsEditModalOpen: (v: boolean) => void;
  setIsDeleteModalOpen: (v: boolean) => void;
  setUpdateError: (v: APIResponse<unknown> | null) => void;
  setIsMounted: (v: boolean) => void;
}) => {
  setIsEditModalOpen(false);
  setIsDeleteModalOpen(false);
  setUpdateError(null);
  setIsMounted(false);
};

export const savedSetsConfirmEdit = async ({
  editSets,
  savedSet,
  onUpdate,
  isMounted,
  setIsMounted,
  setUpdateError,
  setIsEditModalOpen,
  setIsDeleteModalOpen,
  allToDelete,
}: {
  editSets: EditSet[];
  savedSet: DBSavedItem;
  onUpdate: () => void;
  isMounted: boolean;
  setIsMounted: (v: boolean) => void;
  setUpdateError: (v: APIResponse<unknown> | null) => void;
  setIsEditModalOpen: (v: boolean) => void;
  setIsDeleteModalOpen: (v: boolean) => void;
  allToDelete: boolean;
}) => {
  if (isMounted) return;
  setIsMounted(true);

  if (allToDelete) {
    setIsEditModalOpen(false);
    setIsDeleteModalOpen(true);
    setUpdateError(null);
    setIsMounted(false);
    return;
  }

  // Create a new DBSavedItem object with updated values
  const updatedSavedSet: DBSavedItem = {
    ...savedSet,

    poster_sets: editSets.map((editSet, _) => ({
      id: editSet.id,
      title: editSet.title,
      type: editSet.type,
      creator: editSet.creator,
      date_created: editSet.date_created,
      date_updated: editSet.date_updated,
      download_count: editSet.download_count,
      set: editSet,
      images: editSet.images,
      last_downloaded: new Date().toISOString(),
      selected_types: editSet.selected_types,
      auto_download: editSet.auto_download,
      auto_add_new_collection_items: editSet.auto_add_new_collection_items,
      no_auto_upgrade: editSet.no_auto_upgrade,
      to_delete: editSet.to_delete,
    })),
  };

  const response = await UpdateItemInDB(updatedSavedSet);
  if (!response || response.status === "error") {
    log("ERROR", "Saved Sets Shared", "savedSetsConfirmEdit", response?.error?.message || "Unknown error");
    setUpdateError(response);
    setIsMounted(false);
    return;
  }

  setUpdateError(null);
  setIsEditModalOpen(false);
  onUpdate();

  setIsMounted(false);
};

export const savedSetsConfirmDelete = async ({
  savedSet,
  onUpdate,
  isMounted,
  setIsMounted,
  setUpdateError,
  setIsDeleteModalOpen,
}: {
  savedSet: DBSavedItem;
  onUpdate: () => void;
  isMounted: boolean;
  setIsMounted: (v: boolean) => void;
  setUpdateError: (v: APIResponse<unknown> | null) => void;
  setIsDeleteModalOpen: (v: boolean) => void;
}) => {
  if (isMounted) return;
  setIsMounted(true);
  const resp = await DeleteItemFromDB(savedSet);
  if (!resp || resp.status === "error") {
    log("ERROR", "Saved Sets Shared", "savedSetsConfirmDelete", resp?.error?.message || "Unknown error");
    setUpdateError(resp);
    setIsMounted(false);
    return;
  }
  setUpdateError(null);
  setIsDeleteModalOpen(false);
  onUpdate();
  setIsMounted(false);
};

export interface EditSet extends DBPosterSetDetail {
  previousDateUpdated: string;
}

export interface SavedSetEditModalProps {
  open: boolean;
  onClose: () => void;
  editSets: EditSet[];
  setEditSets: React.Dispatch<React.SetStateAction<EditSet[]>>;
  savedSet: DBSavedItem;
  allToDelete: boolean;
  updateError: APIResponse<unknown> | null;
  confirmEdit: () => void;
  refreshedSets?: SetRef[];
  refreshedIncludedItems?: { [tmdb_id: string]: IncludedItem };
}

export const SavedSetEditModal: React.FC<SavedSetEditModalProps> = ({
  open,
  onClose,
  editSets,
  setEditSets,
  savedSet,
  allToDelete,
  updateError,
  confirmEdit,
  refreshedSets,
  refreshedIncludedItems,
}) => {
  const mediuxSiteLink = useMediuxSiteLink();
  const mediaItem = savedSet.media_item;

  const hasImageOf = (set: EditSet, type: (typeof SELECTED_TYPE_LABELS)[number][0]) =>
    (set.images ?? []).some((image) => isImageAvailable(image, type, mediaItem));

  // future picks the types the set has no image of yet, the others are the types it has
  const renderEditTypeBadges = (editSet: EditSet, index: number, future: boolean) => {
    const images = editSet.images ?? [];
    const savedTypes = savedSet.poster_sets.find((set) => set.id === editSet.id)?.selected_types;

    return SELECTED_TYPE_LABELS.map(([type, label]) => {
      // The other sets with the type selected. A set marked for removal doesn't keep its types from the others.
      const others = editSets.filter((item, j) => j !== index && !item.to_delete && item.selected_types?.[type]);
      // A type no set has an image of yet can wait on several sets
      const othersWaiting = others.length > 0 && !others.some((other) => hasImageOf(other, type));
      const setTakesType = editSet.type === "show" || !SEASON_IMAGE_TYPES.includes(type);

      // Keep a saved future type visible after deselecting it so it can be reselected before saving.
      if (!savedTypes?.[type] && !images.some((image) => image.type === type) && !(othersWaiting && setTakesType)) {
        return null;
      }

      const isSelected = !!editSet.selected_types?.[type];
      const isFuture = !hasImageOf(editSet, type);
      if (isFuture !== future) return null;
      // Locked only when another set has an image of the type
      const isTypeDisabled = editSet.to_delete || (!isSelected && others.length > 0 && !othersWaiting);
      const waitingSets = `${others.length === 1 ? "Set" : "Sets"} ${others.map((other) => other.id).join(", ")}`;
      // One sentence a line, so the tooltip is only as wide as its text
      const sharedHint = !othersWaiting
        ? null
        : isFuture
          ? [
              `${waitingSets} also ${others.length === 1 ? "waits" : "wait"} for ${label.toLowerCase()}.`,
              "The first set to get one keeps it.",
            ]
          : [
              `${waitingSets} ${others.length === 1 ? "is" : "are"} waiting for ${label.toLowerCase()}.`,
              "This set has it, so picking it here moves it to this set.",
            ];

      const chip = (
        <button
          key={type}
          type="button"
          aria-pressed={isSelected}
          disabled={isTypeDisabled}
          className={cn(
            "inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-[13px] font-medium transition-colors",
            isSelected
              ? isFuture
                ? "border-yellow-400/40 bg-yellow-400/15 text-yellow-300"
                : "border-[var(--primary-dynamic)] bg-[var(--primary-dynamic)]/15 text-foreground"
              : "border-border text-muted-foreground hover:text-foreground",
            isTypeDisabled ? "cursor-not-allowed opacity-40" : "cursor-pointer"
          )}
          onClick={() => {
            if (isTypeDisabled) return;
            // A set with an image of the type takes it from the sets waiting on it
            const takes = !isSelected && !isFuture;
            setEditSets((prev) =>
              prev.map((item, i) => {
                if (i !== index) {
                  return takes && item.selected_types?.[type]
                    ? { ...item, selected_types: { ...item.selected_types, [type]: false } }
                    : item;
                }
                return {
                  ...item,
                  selected_types: { ...item.selected_types, [type]: !item.selected_types?.[type] },
                };
              })
            );
          }}
        >
          {isSelected && (
            <Check className={cn("h-3.5 w-3.5", !isFuture && "text-[var(--primary-dynamic)]")} strokeWidth={3} />
          )}
          {label}
        </button>
      );

      if (!isTypeDisabled && !isFuture && !sharedHint) return chip;
      return (
        <Tooltip key={type}>
          <TooltipTrigger asChild>{isTypeDisabled ? <span tabIndex={0}>{chip}</span> : chip}</TooltipTrigger>
          <TooltipContent>
            {isTypeDisabled
              ? `Another set already has ${label.toLowerCase()} selected`
              : sharedHint
                ? sharedHint.map((line) => (
                    <span key={line} className="block">
                      {line}
                    </span>
                  ))
                : futureTypeHint}
          </TooltipContent>
        </Tooltip>
      );
    });
  };

  return (
    <Dialog open={open} onOpenChange={onClose}>
      <DialogContent className="z-50 max-h-[85vh] w-[calc(100vw-1rem)] overflow-y-auto sm:max-w-[640px]">
        {/* The item being edited */}
        <DialogHeader className="flex-row items-center gap-4 space-y-0 text-left">
          <div className="w-12 shrink-0 overflow-hidden rounded-md shadow-md shadow-black/30 ring-1 ring-white/5">
            <AssetImage image={mediaItem} imageType="item" className="w-full" frame={false} />
          </div>
          <div className="min-w-0">
            <DialogTitle className="truncate text-lg">Edit {mediaItem.title}</DialogTitle>
            <DialogDescription>Choose what each set downloads, and how it's kept up to date.</DialogDescription>
          </div>
        </DialogHeader>

        <div className="flex flex-col gap-3">
          {editSets.map((editSet, index) => {
            const hasUpdates =
              !!editSet.previousDateUpdated &&
              !!editSet.date_updated &&
              new Date(editSet.date_updated) > new Date(editSet.previousDateUpdated);
            const refreshedSet = refreshedSets?.find((set) => set.id === editSet.id);
            const update = (change: Partial<EditSet>) =>
              setEditSets((prev) => prev.map((item, i) => (i === index ? { ...item, ...change } : item)));

            return (
              <section
                key={editSet.id}
                className={cn(
                  "flex flex-col gap-4 rounded-xl border p-4 transition-colors",
                  editSet.to_delete ? "border-red-500/40 bg-red-500/5" : "border-border bg-secondary/30"
                )}
              >
                {/* The set */}
                <div className="flex items-start justify-between gap-3">
                  <div className={cn("flex min-w-0 flex-1 flex-col gap-1", editSet.to_delete && "opacity-50")}>
                    <div className="flex flex-wrap items-center gap-2">
                      <Link
                        to={mediuxSetURL(mediuxSiteLink, editSet.type, editSet.id)}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="font-semibold hover:text-[var(--primary-dynamic)]"
                      >
                        {editSet.title}
                      </Link>
                      {hasUpdates && <ItemCardChips chips={[{ key: "updates", label: "New images", tone: "green" }]} />}
                    </div>
                    <ItemCardSetLine
                      set={{
                        key: editSet.id,
                        creator: editSet.creator,
                        setID: editSet.id,
                        title: editSet.title,
                        href: setPageHref({
                          id: editSet.id,
                          type: editSet.type,
                          libraryTitle: mediaItem.library_title,
                          tmdbID: mediaItem.tmdb_id,
                          edition: mediaItem.edition,
                        }),
                      }}
                    />
                  </div>
                </div>

                {editSet.to_delete ? (
                  <div className="flex items-center justify-between gap-3 text-sm">
                    <span className="text-red-400">Removed when you save</span>
                    <Button
                      variant="outline"
                      size="sm"
                      className="cursor-pointer"
                      onClick={() => update({ to_delete: false })}
                    >
                      Undo
                    </Button>
                  </div>
                ) : (
                  <>
                    {/* Image types the set has, then the ones it has no image of yet */}
                    {[
                      { label: "Image types", chips: renderEditTypeBadges(editSet, index, false) },
                      { label: "Future types", chips: renderEditTypeBadges(editSet, index, true) },
                    ]
                      .filter(({ chips }) => chips.some(Boolean))
                      .map(({ label, chips }) => (
                        <div key={label} className="flex flex-col gap-2">
                          <span className="flex items-center gap-1.5 text-xs font-medium tracking-wider text-muted-foreground uppercase">
                            {label === "Future types" && <Clock className="h-3 w-3" aria-hidden />}
                            {label}
                          </span>
                          <div className="flex flex-wrap gap-2">{chips}</div>
                        </div>
                      ))}

                    {/* Settings */}
                    <div className="flex flex-col gap-3">
                      <label className="flex cursor-pointer items-center justify-between gap-4">
                        <span className="flex flex-col">
                          <span className="text-sm font-medium">Auto Download</span>
                          <span className="text-xs text-muted-foreground">
                            Check this set for new images on your Auto Download schedule
                          </span>
                        </span>
                        <Switch
                          checked={editSet.auto_download}
                          onCheckedChange={(checked) => update({ auto_download: checked })}
                        />
                      </label>
                      <label className="flex cursor-pointer items-center justify-between gap-4">
                        <span className="flex flex-col">
                          <span className="text-sm font-medium">Auto Upgrade</span>
                          <span className="text-xs text-muted-foreground">
                            Replace this set with a favorite creator's set when there is one
                          </span>
                        </span>
                        <Switch
                          checked={!editSet.no_auto_upgrade}
                          onCheckedChange={(checked) => update({ no_auto_upgrade: !checked })}
                        />
                      </label>
                    </div>

                    {/* Actions */}
                    <div className="flex items-center justify-between gap-2 border-t border-border pt-3">
                      {refreshedSets && refreshedIncludedItems ? (
                        <DownloadModal
                          baseSetInfo={editSet}
                          formItems={setRefsToFormItems(refreshedSet ? [refreshedSet] : [], refreshedIncludedItems)}
                          trigger={
                            <Button variant="outline" size="sm" className="gap-2 cursor-pointer">
                              <Download className="h-4 w-4" />
                              Redownload
                            </Button>
                          }
                        />
                      ) : (
                        <span />
                      )}
                      <Button
                        variant="ghost"
                        size="sm"
                        className="gap-2 text-red-400 hover:text-red-400 cursor-pointer"
                        onClick={() => update({ to_delete: true })}
                      >
                        <Trash2 className="h-4 w-4" />
                        Remove set
                      </Button>
                    </div>
                  </>
                )}
              </section>
            );
          })}
        </div>

        {updateError && <ErrorMessage error={updateError} />}

        <DialogFooter>
          <Button variant="outline" className="cursor-pointer" onClick={onClose}>
            Cancel
          </Button>
          <Button className="cursor-pointer" variant={allToDelete ? "destructive" : "default"} onClick={confirmEdit}>
            {allToDelete ? (editSets.length === 1 ? "Delete set" : "Delete all") : "Save"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
};

export interface SavedSetDeleteModalProps {
  open: boolean;
  onClose: () => void;
  title: string;
  confirmDelete: () => void;
}

export const SavedSetDeleteModal: React.FC<SavedSetDeleteModalProps> = ({ open, onClose, title, confirmDelete }) => (
  <Dialog open={open} onOpenChange={onClose}>
    <DialogContent className={cn("z-50", "max-h-[80vh] overflow-y-auto", "sm:max-w-[700px]", "border border-red-500")}>
      <DialogHeader>
        <DialogTitle>Confirm Delete</DialogTitle>
        <DialogDescription>
          Are you sure you want to delete all sets for '{title}'? This action cannot be undone.
        </DialogDescription>
      </DialogHeader>
      <DialogFooter>
        <Button variant="outline" className="hover:text-primary active:scale-95 hover:brightness-120" onClick={onClose}>
          Cancel
        </Button>
        <Button
          variant="ghost"
          className="text-destructive border-1 shadow-none hover:text-red-500 cursor-pointer"
          onClick={confirmDelete}
        >
          Delete
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
);

export interface SavedSetsListProps {
  savedSet: DBSavedItem;
  layout: "table" | "card";
}

export const SavedSetsList: React.FC<SavedSetsListProps> = ({ savedSet, layout }) => {
  const sets = savedSet.poster_sets;
  if (sets.length === 0) return null;
  const heading = sets.length > 1 ? "Sets:" : "Set:";

  if (layout === "card") {
    return (
      <div className="w-full">
        <span className="text-sm text-muted-foreground">{heading}</span>
        <ul className="flex flex-col gap-1">
          {sets.map((ps) => (
            <li key={ps.id} className="flex flex-row items-center justify-between rounded-sm hover:bg-muted/50">
              <span className="text-primary text-sm shrink-0">{ps.id}</span>

              <div className="flex items-center gap-1">
                <Avatar className="rounded-lg mr-1 w-4 h-4">
                  <AvatarImage src={`/api/images/mediux/avatar?username=${ps.creator}`} className="w-4 h-4" />
                  <AvatarFallback className="">
                    <User className="w-4 h-4" />
                  </AvatarFallback>
                </Avatar>
                <Link to={`/creator/${ps.creator}`} className="text-primary hover:underline text-xs text-right">
                  {ps.creator || ""}
                </Link>
                <FavoriteRankBadge username={ps.creator} className="ml-1" />
              </div>
            </li>
          ))}
        </ul>
      </div>
    );
  }

  // layout === "table"
  return (
    <div className="w-full">
      <ul className="flex flex-col gap-0">
        {sets.map((ps) => (
          <li key={ps.id} className="flex flex-row gap-4 items-center rounded-sm px-2 py-1 hover:bg-muted/50">
            <span className="text-primary text-sm">{ps.id}</span>
            <span className="text-muted-foreground text-xs">—</span>
            <div className="flex items-center gap-1">
              <Avatar className="rounded-lg mr-1 w-4 h-4">
                <AvatarImage src={`/api/images/mediux/avatar?username=${ps.creator}`} className="w-4 h-4" />
                <AvatarFallback className="">
                  <User className="w-4 h-4" />
                </AvatarFallback>
              </Avatar>
              <Link to={`/creator/${ps.creator}`} className="text-primary hover:underline text-xs text-right">
                {ps.creator || ""}
              </Link>
              <FavoriteRankBadge username={ps.creator} className="ml-1" />
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
};

// upgradeSavedItem replaces the item's saved sets with a set from a higher ranked favorite creator
export const upgradeSavedItem = async (item: DBSavedItem) => {
  const title = item.media_item.title;
  const id = `upgrade-${item.media_item.tmdb_id}-${item.media_item.library_title}`;
  toast.loading(`Checking '${title}' for an upgrade...`, { id });
  const response = await UpgradeSavedSets([
    {
      tmdb_id: item.media_item.tmdb_id,
      library_title: item.media_item.library_title,
      edition: item.media_item.edition ?? "",
    },
  ]);
  if (response.status === "error" || !response.data) {
    toast.error(response.error?.message || `Could not upgrade '${title}'`, { id });
  } else if (response.data.upgraded > 0) {
    toast.success(`'${title}' was upgraded, the new set is in the Download Queue.`, { id });
  } else if (response.data.checked === 0) {
    toast.info(`Auto Upgrade is off for the sets of '${title}', so they're kept.`, { id });
  } else {
    toast.info(`None of your favorite creators ranked above this set's creator have a set for '${title}'.`, { id });
  }
};
