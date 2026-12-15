import { collectionImageName, joinNames } from "@/helper/format-image-type";
import { mediuxSetURL, useMediuxSiteLink } from "@/helper/mediux-links";
import {
  GetCollectionSetImages,
  type SavedCollection,
  SetSavedCollectionAutoDownload,
  SetSavedCollectionTypes,
} from "@/services/database/saved-collections";
import { Loader } from "lucide-react";
import { toast } from "sonner";

import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router";

import { AssetImage } from "@/components/shared/asset-image";
import { type CollectionImageChoice, CollectionImagePicker } from "@/components/shared/collection-image-picker";
import { ItemCardSetLine } from "@/components/shared/item-card";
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

import type { ImageFile } from "@/types/media-and-posters/sets";
import { DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS } from "@/types/ui-options";

const sectionLabelClass = "text-xs font-medium tracking-wider text-muted-foreground uppercase";

// The label of a collection image type, without Collection
const labelOf = (type: string) =>
  DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS.find((opt) => opt.value === type)?.label.replace(/^Collection /, "") ?? type;

// SavedCollectionEditModal picks which images each of a saved collection's sets keeps up to date
export function SavedCollectionEditModal({
  collection,
  open,
  onClose,
  onSaved,
  onDelete,
}: {
  collection: SavedCollection;
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
  onDelete: () => void;
}) {
  const mediuxSiteLink = useMediuxSiteLink();

  // Each set once, in the order its images were saved
  const sets = useMemo(
    () =>
      collection.images.reduce<{ id: string; title: string; creator: string }[]>((list, image) => {
        if (!list.some((set) => set.id === image.set_id))
          list.push({ id: image.set_id, title: image.set_title, creator: image.set_creator });
        return list;
      }, []),
    [collection.images]
  );
  const savedPicks = useMemo(
    () =>
      Object.fromEntries(collection.images.map((image) => [image.image_type, image.set_id])) as Record<string, string>,
    [collection.images]
  );

  const [picks, setPicks] = useState<Record<string, string>>(savedPicks);
  const [autoDownload, setAutoDownload] = useState(collection.auto_download);
  const [setImages, setSetImages] = useState<Record<string, ImageFile[] | undefined>>({});
  // The types the main media server doesn't take, and its name
  const [notTaken, setNotTaken] = useState<{ types: string[]; server: string }>({ types: [], server: "" });
  const [saving, setSaving] = useState(false);

  // Start from what's saved, and get each set's collection images from MediUX
  useEffect(() => {
    if (!open) return;
    setPicks(savedPicks);
    setAutoDownload(collection.auto_download);
    setSetImages({});
    for (const set of sets) {
      void GetCollectionSetImages(set.id).then((response) => {
        const images = response.status === "success" && response.data ? [...response.data.images] : [];
        if (response.status === "success" && response.data) {
          setNotTaken({ types: response.data.not_taken ?? [], server: response.data.media_server });
        }
        // The saved images the set doesn't have on MediUX, or all of them when MediUX doesn't answer
        for (const image of collection.images) {
          if (image.set_id !== set.id || !image.image_id || images.some((img) => img.type === image.image_type))
            continue;
          images.push({ id: image.image_id, type: image.image_type, modified: image.last_downloaded } as ImageFile);
        }
        setSetImages((current) => ({ ...current, [set.id]: images }));
      });
    }
  }, [open, sets, savedPicks, collection.auto_download, collection.images]);

  const pickedTypes = Object.keys(picks);
  const added = pickedTypes.filter((type) => savedPicks[type] !== picks[type]);
  const removed = Object.keys(savedPicks).filter((type) => !picks[type]);
  const typesChanged = added.length > 0 || removed.length > 0;
  const changed = typesChanged || autoDownload !== collection.auto_download;

  const save = async () => {
    if (pickedTypes.length === 0) {
      onDelete();
      return;
    }
    setSaving(true);
    try {
      if (typesChanged) {
        const response = await SetSavedCollectionTypes(
          collection,
          pickedTypes.map((type) => {
            const set = sets.find((s) => s.id === picks[type]);
            return {
              image_type: type,
              set_id: picks[type],
              set_title: set?.title ?? "",
              set_creator: set?.creator ?? "",
            };
          })
        );
        if (response.status === "error") {
          toast.error(response.error?.message || "Couldn't change the collection's images");
          return;
        }
        const names = joinNames(added.map((type) => collectionImageName(type)));
        if (response.data?.problem) {
          toast.warning(`Saved, but the ${names} couldn't be downloaded yet`, {
            description: `${response.data.problem}. Auto Download tries again.`,
          });
        } else if (added.length > 0) {
          toast.success(`Downloading the ${names} in the Download Queue`);
        }
      }
      if (autoDownload !== collection.auto_download) {
        const response = await SetSavedCollectionAutoDownload(collection, autoDownload);
        if (response.status === "error") {
          toast.error(response.error?.message || "Couldn't change Auto Download");
          return;
        }
      }
      if (added.length === 0) toast.success(`Saved "${collection.collection_title}"`);
      onSaved();
      onClose();
    } finally {
      setSaving(false);
    }
  };

  const server = collection.collection;
  const savedPoster = collection.images.find((image) => image.image_type === "collection_poster" && image.image_id);

  return (
    <Dialog open={open} onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="z-50 max-h-[85vh] w-[calc(100vw-1rem)] overflow-y-auto sm:max-w-[640px] [&>*]:min-w-0">
        {/* The collection being edited */}
        <DialogHeader className="flex-row items-center gap-4 space-y-0 text-left">
          <div className="w-12 shrink-0 overflow-hidden rounded-md shadow-md shadow-black/30 ring-1 ring-white/5">
            {server ? (
              <AssetImage image={server} imageType="collection" className="w-full" frame={false} />
            ) : (
              <AssetImage
                image={{ id: savedPoster?.image_id ?? "", modified: savedPoster?.last_downloaded } as ImageFile}
                imageType="mediux"
                className="w-full"
                frame={false}
              />
            )}
          </div>
          <div className="min-w-0">
            <DialogTitle className="truncate text-lg">Edit {collection.collection_title}</DialogTitle>
            <DialogDescription>Choose which images each set keeps up to date.</DialogDescription>
          </div>
        </DialogHeader>

        <div className="flex flex-col gap-3">
          {sets.map((set) => {
            const images = setImages[set.id];
            const choices: CollectionImageChoice[] = DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS.flatMap((opt) => {
              const image = images?.find((img) => img.type === opt.value);
              if (!image) return [];
              const label = labelOf(opt.value);
              const keptBy = picks[opt.value];
              const savedHere = savedPicks[opt.value] === set.id;
              const isNew = keptBy === set.id && !savedHere;
              // A type the media server doesn't take can only be removed
              const skipped = notTaken.types.includes(opt.value);
              return [
                {
                  type: opt.value,
                  label,
                  image,
                  note: isNew ? "Downloads when you save" : undefined,
                  noteTone: "primary",
                  help: skipped && savedHere ? `${notTaken.server} skips collection ${label.toLowerCase()}` : undefined,
                  disabledReason:
                    keptBy && keptBy !== set.id
                      ? `Another set keeps the ${label.toLowerCase()}`
                      : skipped && !savedHere
                        ? `${notTaken.server} doesn't take collection ${label.toLowerCase()}`
                        : undefined,
                },
              ];
            });
            return (
              <section key={set.id} className="flex flex-col gap-3 rounded-xl border border-border bg-secondary/30 p-4">
                <div className="flex min-w-0 flex-col gap-1">
                  <Link
                    to={mediuxSetURL(mediuxSiteLink, "collection", set.id)}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="font-semibold [overflow-wrap:anywhere] hover:text-[var(--primary-dynamic)]"
                  >
                    {set.title || `Set ${set.id}`}
                  </Link>
                  <ItemCardSetLine
                    set={{ key: set.id, creator: set.creator, setID: set.id, alignIDRight: true, title: set.title }}
                  />
                </div>
                <div className="flex flex-col gap-2">
                  <span className={sectionLabelClass}>Collection images</span>
                  {!images ? (
                    <span className="flex h-28 items-center gap-2 text-sm text-muted-foreground">
                      <Loader className="h-4 w-4 animate-spin" />
                      Getting the set's images from MediUX
                    </span>
                  ) : (
                    <CollectionImagePicker
                      choices={choices}
                      selected={pickedTypes.filter((type) => picks[type] === set.id)}
                      disabled={saving}
                      onToggle={(type) =>
                        setPicks((current) => {
                          const next = { ...current };
                          if (next[type] === set.id) delete next[type];
                          else if (!next[type]) next[type] = set.id;
                          return next;
                        })
                      }
                    />
                  )}
                </div>
              </section>
            );
          })}

          <label className="flex cursor-pointer items-center justify-between gap-4 rounded-xl border border-border bg-secondary/30 p-4">
            <span className="flex flex-col">
              <span className="text-sm font-medium">Auto Download</span>
              <span className="text-xs text-muted-foreground">
                Check the collection for new images on your Auto Download schedule
              </span>
            </span>
            <Switch checked={autoDownload} onCheckedChange={setAutoDownload} disabled={saving} />
          </label>

          {removed.length > 0 && pickedTypes.length > 0 && (
            <p className="text-xs text-muted-foreground">
              The {joinNames(removed.map((type) => collectionImageName(type)))}{" "}
              {removed.length === 1
                ? "stays on your media server, aura just stops keeping it"
                : "stay on your media server, aura just stops keeping them"}{" "}
              up to date.
            </p>
          )}
        </div>

        <DialogFooter>
          <Button variant="outline" className="cursor-pointer" onClick={onClose} disabled={saving}>
            Cancel
          </Button>
          <Button
            className="cursor-pointer"
            variant={pickedTypes.length === 0 ? "destructive" : "default"}
            onClick={() => void save()}
            disabled={saving || !changed}
          >
            {saving && <Loader className="h-4 w-4 animate-spin" />}
            {pickedTypes.length === 0 ? "Delete collection" : "Save"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
