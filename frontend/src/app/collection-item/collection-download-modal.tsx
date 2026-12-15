import type { CollectionItem } from "@/app/collections/page";
import { formatDownloadSize } from "@/helper/format-download-size";
import { makePlural } from "@/helper/make_plural";
import { mediuxSetURL, useMediuxSiteLink } from "@/helper/mediux-links";
import { DownloadImageFileForCollectionItem } from "@/services/downloads/download-collection-image";
import { zodResolver } from "@hookform/resolvers/zod";
import { Download, LoaderIcon, User, X } from "lucide-react";
import { z } from "zod";

import { useEffect, useMemo, useRef, useState } from "react";
import React from "react";
import { useForm, useWatch } from "react-hook-form";
import { Link } from "react-router";

import { CollectionImagePicker } from "@/components/shared/collection-image-picker";
import { type TaskStatus, sectionLabelClass } from "@/components/shared/download-modal";
import { DownloadProgressBar } from "@/components/shared/download-progress-bar";
import { FavoriteRankBadge } from "@/components/shared/favorite-rank-badge";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogOverlay,
  DialogPortal,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Form, FormField } from "@/components/ui/form";

import { log } from "@/lib/logger";
import { useUserPreferencesStore } from "@/lib/stores/global-user-preferences";

import type { CollectionItemImageFile, CollectionItemSetRef } from "@/types/media-and-posters/sets";
import {
  DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS,
  TYPE_DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS,
} from "@/types/ui-options";

export interface CollectionsDownloadModalProps {
  item: CollectionItem;
  set: CollectionItemSetRef;
  trigger?: React.ReactNode; // Opens the modal, a download icon when not given
}

const downloadSchema = z.object({
  types: z.array(z.enum(DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS.map((opt) => opt.value) as [string, ...string[]])),
});

const CollectionsDownloadModal: React.FC<CollectionsDownloadModalProps> = ({ item, set, trigger }) => {
  const mediuxSiteLink = useMediuxSiteLink();
  const [isMounted, setIsMounted] = useState(false);

  // Cancel Button Text
  const [cancelButtonText, setCancelButtonText] = useState<string>("Cancel");

  // Download Button Text
  const [downloadButtonText, setDownloadButtonText] = useState<string>("Download");

  // Each image's progress and error, by type
  const [progress, setProgress] = useState<Partial<Record<string, string>>>({});
  const [errors, setErrors] = useState<Partial<Record<string, string>>>({});

  // User Preferences
  const { downloadDefaults } = useUserPreferencesStore();

  // The set's collection images, in the order they're downloaded
  const collectionImages = useMemo(
    () =>
      DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS.flatMap((opt) => {
        const image = set.images.find((img) => img.type === opt.value);
        return image ? [{ type: opt.value, label: opt.label.replace(/^Collection /, ""), image }] : [];
      }),
    [set.images]
  );
  const defaultTypes = useMemo(
    () => collectionImages.map(({ type }) => type).filter((type) => downloadDefaults.includes(type)),
    [collectionImages, downloadDefaults]
  );

  const form = useForm({
    resolver: zodResolver(downloadSchema),
    defaultValues: { types: defaultTypes },
  });

  // Reset form on mount
  useEffect(() => {
    form.reset({ types: defaultTypes });
  }, [form, defaultTypes]);

  const selectedTypes = useWatch({ control: form.control, name: "types" }) ?? [];
  const selectedImages = collectionImages.filter(({ type }) => selectedTypes.includes(type));
  const numberOfImagesSelected = selectedImages.length;
  const sizeOfImagesSelected = formatDownloadSize(
    selectedImages.reduce((size, { image }) => size + (image.file_size || 0), 0)
  );

  // Function - Close Modal
  const handleClose = () => {
    form.reset();
    // Reset progress and errors
    setProgress({});
    setErrors({});
    resetProgressValues();
    progressDownloadRef.current = 0;
  };

  type ProgressValues = {
    value: number;
  };

  // Download Progress
  const [progressValues, setProgressValues] = useState<ProgressValues>({
    value: 0,
  });

  const progressRef = useRef(0);
  const progressIncrementRef = useRef(0);
  const progressDownloadRef = useRef(0);

  const updateProgressValue = (value: number) => {
    // Update the ref immediately
    progressRef.current = Math.min(value, 100);

    // Update the state
    setProgressValues((prev) => ({
      ...prev,
      value: progressRef.current,
    }));
  };

  const resetProgressValues = () => {
    progressRef.current = 0;
    progressIncrementRef.current = 0;
    progressDownloadRef.current = 0;
    setProgressValues({
      value: 0,
    });
  };

  const downloadImageFileAndApply = async (
    imageType: TYPE_DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS,
    collectionItem: CollectionItem,
    imageFile: CollectionItemImageFile
  ) => {
    let isDone = false;
    let interval: ReturnType<typeof setTimeout> | undefined;
    const imageLabel =
      DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS.find((opt) => opt.value === imageType)?.label || imageType;

    try {
      setProgress((prev) => ({
        ...prev,
        [`${imageType}_progress`]: `Downloading ${imageLabel}...`,
      }));

      const targetProgress = progressRef.current + progressIncrementRef.current;
      let currentProgress = progressRef.current;

      // Start progress animation
      interval = setInterval(() => {
        if (currentProgress < targetProgress && !isDone) {
          currentProgress += 1;
          updateProgressValue(currentProgress);
        }
      }, 50);

      const response = await DownloadImageFileForCollectionItem(
        imageType,
        collectionItem,
        imageFile,
        { id: set.id, title: set.title, type: set.type, creator: set.creator },
        set.collection_id
      );
      if (response.status === "error") {
        throw new Error(response.error?.message || `Unknown error downloading ${imageLabel}`);
      }

      // Mark as done and set progress to target
      isDone = true;
      clearInterval(interval);
      updateProgressValue(targetProgress);

      setProgress((prev) => ({
        ...prev,
        [`${imageType}_progress`]: `Downloaded ${imageLabel}`,
      }));
    } catch {
      isDone = true;
      if (interval) clearInterval(interval);
      setProgress((prev) => ({
        ...prev,
        [`${imageType}_progress`]: `Failed to download ${imageLabel}`,
      }));
      setErrors((prev) => ({
        ...prev,
        [`${imageType}_error`]: `Failed to download ${imageLabel}.`,
      }));
    } finally {
      updateProgressValue(progressRef.current + progressIncrementRef.current);
    }
  };

  const onSubmit = async (data: z.infer<typeof downloadSchema>) => {
    if (isMounted) return;

    const toDownload = collectionImages.filter(({ type }) => data.types.includes(type));
    if (toDownload.length === 0) {
      return;
    }

    setIsMounted(true);

    try {
      // Reset errors and progress
      setErrors({});
      setProgress({});
      resetProgressValues();
      progressDownloadRef.current = 0;

      log("INFO", "Collections Download Modal", "Debug Info", "Form submitted with data:", {
        data,
        item,
        set,
      });
      log("INFO", "Download Modal", "Debug Info", "Logging progress values:", progressValues);
      updateProgressValue(1);

      // Progress Increment Calculation
      progressIncrementRef.current = 95 / (toDownload.length * 2); // Multiply by 2 for start and end progress

      for (const { type, image } of toDownload) {
        await downloadImageFileAndApply(type, item, image);
      }

      updateProgressValue(100);
    } catch (error) {
      log("ERROR", "Collections Download Modal", "Debug Info", "Download Error:", error);
    } finally {
      setIsMounted(false);
      setDownloadButtonText("Download");
      setCancelButtonText("Close");
    }
  };

  const logInfoForPage = () => {
    log("INFO", "Collections Download Modal", "Debug Info", "Rendering with props:", {
      item,
      set,
      collectionImages,
      downloadDefaults,
    });
  };

  // How each image's download went
  const statusOf = (text?: string): TaskStatus | undefined => {
    const lower = text?.toLowerCase() ?? "";
    if (lower.startsWith("downloading")) return "in-progress";
    if (lower.startsWith("downloaded")) return "completed";
    if (lower.startsWith("failed")) return "failed";
    return undefined;
  };

  const images = collectionImages.map((image) => ({ ...image, status: statusOf(progress[`${image.type}_progress`]) }));
  const errorList = images.map(({ type }) => errors[`${type}_error`]).filter((error) => !!error);

  return (
    <Dialog
      onOpenChange={(open) => {
        if (!open) {
          handleClose();
        }
      }}
    >
      <DialogTrigger asChild>
        {trigger ?? <Download className="h-5 w-5 sm:h-7 sm:w-7 cursor-pointer active:scale-95 hover:text-primary" />}
      </DialogTrigger>
      <DialogPortal>
        <DialogOverlay />
        <DialogContent className="z-50 max-h-[85vh] w-[calc(100vw-1rem)] overflow-x-hidden overflow-y-auto sm:max-w-[640px] [&>*]:min-w-0">
          <DialogHeader className="gap-1 text-left">
            <DialogTitle onClick={logInfoForPage} className="text-lg [overflow-wrap:anywhere]">
              {set.title}
            </DialogTitle>
            <DialogDescription asChild>
              <div className="flex min-w-0 items-center gap-1.5 text-[13px] text-muted-foreground">
                <Avatar className="h-[18px] w-[18px] shrink-0 rounded-full">
                  <AvatarImage src={`/api/images/mediux/avatar?username=${set.creator}`} />
                  <AvatarFallback>
                    <User className="h-3 w-3" />
                  </AvatarFallback>
                </Avatar>
                <Link to={`/creator/${set.creator}`} className="truncate text-foreground/90 hover:underline">
                  {set.creator}
                </Link>
                <FavoriteRankBadge username={set.creator} />
                <span aria-hidden="true">·</span>
                <Link
                  to={mediuxSetURL(mediuxSiteLink, set.type, set.id)}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="shrink-0 hover:text-[var(--primary-dynamic)]"
                >
                  Set {set.id}
                </Link>
                <span aria-hidden="true">·</span>
                <span className="truncate">{item.library_title}</span>
              </div>
            </DialogDescription>
          </DialogHeader>

          <Form {...form}>
            <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-3">
              {/* The collection's images, picked by clicking them, green when downloaded and red when failed */}
              <section className="flex flex-col gap-3 rounded-xl border border-border bg-secondary/30 p-4">
                <div className="flex flex-col">
                  <span className="font-semibold [overflow-wrap:anywhere]">{item.title}</span>
                  <span className="text-[13px] text-muted-foreground">
                    Collection · {item.child_count} {makePlural(item.child_count, "movie")}
                  </span>
                </div>
                <div className="flex flex-col gap-2">
                  <span className={sectionLabelClass}>Collection images</span>
                  <FormField
                    control={form.control}
                    name="types"
                    render={({ field }) => (
                      <CollectionImagePicker
                        choices={images.map(({ type, label, image, status }) => ({
                          type,
                          label,
                          image,
                          status,
                          note: set.saved_collection_types?.includes(type) ? "Saved" : undefined,
                          help:
                            type === "collection_square_art"
                              ? `${label}, applied on Plex only. Other media servers skip it.`
                              : undefined,
                        }))}
                        selected={field.value}
                        disabled={isMounted}
                        onToggle={(type) =>
                          field.onChange(
                            field.value.includes(type) ? field.value.filter((t) => t !== type) : [...field.value, type]
                          )
                        }
                      />
                    )}
                  />
                </div>
              </section>

              {numberOfImagesSelected === 0 && (
                <div className="text-sm text-red-400">
                  No image types selected for download. Please select at least one image type to download.
                </div>
              )}

              {/* Progress */}
              {progressValues.value > 0 && (
                <DownloadProgressBar
                  value={progressValues.value}
                  label={images
                    .map(({ type }) => progress[`${type}_progress`])
                    .find((status) => status?.toLowerCase().startsWith("downloading"))}
                  hasErrors={errorList.length > 0}
                />
              )}

              {/* Errors */}
              {errorList.length > 0 && (
                <div className="flex flex-col gap-1 text-sm text-red-400">
                  {errorList.map((error) => (
                    <p key={error} className="flex items-center gap-1.5">
                      <X className="h-4 w-4 shrink-0" />
                      {error}
                    </p>
                  ))}
                </div>
              )}

              {/* The count and size, on two lines on a phone, then the buttons */}
              <DialogFooter className="flex-row flex-wrap items-center gap-3 border-t border-border pt-4 sm:justify-between">
                {numberOfImagesSelected > 0 && (
                  <span className="flex flex-col text-xs leading-snug text-muted-foreground tabular-nums sm:flex-row sm:gap-1.5 sm:text-sm">
                    <span>
                      {numberOfImagesSelected} {numberOfImagesSelected === 1 ? "image" : "images"}
                    </span>
                    <span aria-hidden="true" className="hidden sm:inline">
                      ·
                    </span>
                    <span>~{sizeOfImagesSelected}</span>
                  </span>
                )}
                <div className="ml-auto flex gap-2">
                  <DialogClose asChild>
                    <Button variant="outline" className="cursor-pointer" onClick={() => handleClose()}>
                      {cancelButtonText}
                    </Button>
                  </DialogClose>
                  <Button type="submit" className="cursor-pointer" disabled={isMounted || numberOfImagesSelected === 0}>
                    {isMounted ? <LoaderIcon className="h-4 w-4 animate-spin" /> : <Download className="h-4 w-4" />}
                    {downloadButtonText}
                  </Button>
                </div>
              </DialogFooter>
            </form>
          </Form>
        </DialogContent>
      </DialogPortal>
    </Dialog>
  );
};

export default CollectionsDownloadModal;
