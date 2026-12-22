import type { CollectionItem } from "@/app/collections/page";
import { makePlural } from "@/helper/make_plural";
import { mediuxSetURL, useMediuxSiteLink } from "@/helper/mediux-links";
import { DownloadImageFileForCollectionItem } from "@/services/downloads/download-collection-image";
import { zodResolver } from "@hookform/resolvers/zod";
import { Database, Download, LoaderIcon, X } from "lucide-react";
import { z } from "zod";

import { useEffect, useMemo, useRef, useState } from "react";
import React from "react";
import { useForm, useWatch } from "react-hook-form";

import { AssetImage } from "@/components/shared/asset-image";
import {
  COLLECTION_SQUARE_ART_HELP,
  NothingPicked,
  type TaskStatus,
  TypeChip,
  panelClass,
  sectionLabelClass,
  statusChipClass,
} from "@/components/shared/download-modal";
import { DownloadPreview } from "@/components/shared/download-modal-preview";
import { DownloadProgressBar } from "@/components/shared/download-progress-bar";
import {
  DownloadWindow,
  DownloadWindowBody,
  DownloadWindowCount,
  DownloadWindowHeader,
  type WindowView,
  useWindowSize,
  windowFooterClass,
  windowStatusClass,
} from "@/components/shared/download-window";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogFooter, DialogTrigger } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form";

import { cn } from "@/lib/cn";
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
  onDownloaded?: () => void; // An image was downloaded
}

const downloadSchema = z.object({
  types: z.array(z.enum(DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS.map((opt) => opt.value) as [string, ...string[]])),
});

const CollectionsDownloadModal: React.FC<CollectionsDownloadModalProps> = ({ item, set, trigger, onDownloaded }) => {
  const mediuxSiteLink = useMediuxSiteLink();
  const [isMounted, setIsMounted] = useState(false);

  // Below a wide screen, the options and what downloads are two views
  const { phone } = useWindowSize();
  const [view, setView] = useState<WindowView>("options");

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
  const sizeOfImagesSelected = selectedImages.reduce((size, { image }) => size + (image.file_size || 0), 0);
  // Picks or unpicks an image, from its type or the image itself
  const toggleType = (type: string) => {
    const types = form.getValues("types");
    form.setValue("types", types.includes(type) ? types.filter((t) => t !== type) : [...types, type]);
  };

  // Function - Close Modal
  const handleClose = () => {
    form.reset();
    setView("options");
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
      onDownloaded?.();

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
      {/* The same window as the media item's */}
      <DownloadWindow>
        <DownloadWindowHeader
          title={set.title}
          onTitleClick={logInfoForPage}
          creator={set.creator}
          link={{ label: `Set ${set.id}`, href: mediuxSetURL(mediuxSiteLink, set.type, set.id) }}
          view={view}
          onViewChange={setView}
          imageCount={numberOfImagesSelected}
        />

        <Form {...form}>
          <form onSubmit={form.handleSubmit(onSubmit)} className="flex min-h-0 flex-1 flex-col gap-0">
            {/* The collection's images, and their types, green when downloaded and red when failed */}
            <DownloadWindowBody
              view={view}
              preview={
                <DownloadPreview
                  roomy={!phone}
                  items={[]}
                  creator={set.creator}
                  collection={{
                    title: item.title,
                    ratingKey: item.rating_key,
                    images: collectionImages.map(({ image }) => image),
                    selected: selectedTypes,
                    toggle: isMounted ? undefined : toggleType,
                  }}
                />
              }
            >
              <section
                className={cn(
                  panelClass,
                  errorList.length > 0
                    ? "border-red-500/40 bg-red-500/5"
                    : images.some(({ status }) => status === "completed") && !isMounted
                      ? "border-green-500/40 bg-green-500/5"
                      : "border-border bg-secondary/30"
                )}
              >
                <div className="flex flex-wrap items-center gap-3">
                  <div className="w-10 shrink-0 overflow-hidden rounded-md bg-secondary/40 shadow-md shadow-black/30 ring-1 ring-white/5">
                    <AssetImage image={item} imageType="collection" className="w-full" frame={false} />
                  </div>
                  <div className="flex min-w-0 flex-1 flex-col">
                    <span className="line-clamp-2 font-semibold leading-snug [overflow-wrap:anywhere]">
                      {item.title}
                    </span>
                    <span className="truncate text-[13px] text-muted-foreground">
                      {[`${item.child_count} ${makePlural(item.child_count, "movie")}`, item.library_title]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </div>
                  {!!set.saved_collection_types?.length && (
                    <span className={cn(statusChipClass, "cursor-default bg-green-500/15 text-green-400")}>
                      <Database className="h-3 w-3" />
                      Saved
                    </span>
                  )}
                </div>
                <div className="flex flex-col gap-2">
                  <span className={sectionLabelClass}>Collection images</span>
                  <div className="flex flex-wrap gap-2">
                    {images.map(({ type, label, status }) => (
                      <TypeChip
                        key={type}
                        label={label}
                        checked={selectedTypes.includes(type)}
                        status={status}
                        saved={set.saved_collection_types?.includes(type)}
                        disabled={isMounted}
                        title={type === "collection_square_art" ? COLLECTION_SQUARE_ART_HELP : undefined}
                        onClick={() => toggleType(type)}
                      />
                    ))}
                  </div>
                </div>
              </section>
              {numberOfImagesSelected === 0 && <NothingPicked />}
            </DownloadWindowBody>

            <div className={windowStatusClass}>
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
            </div>

            <DialogFooter className={windowFooterClass}>
              {numberOfImagesSelected > 0 && (
                <DownloadWindowCount images={numberOfImagesSelected} size={sizeOfImagesSelected} />
              )}
              <div className="ml-auto flex shrink-0 gap-2">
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
      </DownloadWindow>
    </Dialog>
  );
};

export default CollectionsDownloadModal;
