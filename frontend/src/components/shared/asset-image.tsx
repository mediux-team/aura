import type { CollectionItem } from "@/app/collections/page";
import { formatDateAndTime } from "@/helper/format-date-last-updates";
import { formatDownloadSize } from "@/helper/format-download-size";
import { downloadImageFileForMediaItem } from "@/services/downloads/download-image";
import { decode, isBlurhashValid } from "blurhash";
import { Check, Download, Link2 } from "lucide-react";
import { toast } from "sonner";

import { createContext, useContext, useMemo, useRef, useState } from "react";

import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";

import { cn } from "@/lib/cn";
import { copyText } from "@/lib/copy-text";
import { type AspectRatio, getAspectRatioClass, getImageSizes, resizedImage, resizedSrcSet } from "@/lib/image-sizes";
import { log } from "@/lib/logger";
import { mediuxImageURL } from "@/lib/mediux-image-url";
import { useUserPreferencesStore } from "@/lib/stores/global-user-preferences";

import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";
import type { CollectionItemImageFile, ImageFile, IncludedItem } from "@/types/media-and-posters/sets";

interface AssetImageProps {
  image: ImageFile | MediaItem | CollectionItem | string | CollectionItemImageFile;
  imageType: "item" | "collection" | "mediux" | "url";
  aspect?: AspectRatio;
  className?: string;
  imageClassName?: string;
  priority?: boolean;
  matchedToItem?: boolean;
  includedItems?: { [key: string]: IncludedItem };
  frame?: boolean; // The rounded border around the image, off when the image is in its own frame
  frameClassName?: string; // Classes for the image's frame, like another aspect
  captions?: boolean; // The image's name and date under it, when they're turned on
}

/**
 * Decodes a blurhash string to a data URL using canvas
 * @param blurhash The blurhash string (3x3 components, ~15-20 chars)
 * @returns Data URL string ready for blurDataURL prop, or undefined on error
 */
function decodeBlurhashToDataURL(blurhash: string): string | undefined {
  try {
    // Debug: Warn if blurhash is longer than expected for 3x3 components (~15-20 chars)
    if (blurhash.length > 30) {
      log(
        "WARN",
        "AssetImage",
        "decodeBlurhashToDataURL",
        `Large blurhash detected (${blurhash.length} chars). Expected 3x3 components (~15-20 chars).`
      );
    }

    // Some blurhash strings from MediUX are malformed, so skip the blur placeholder for those
    const validation = isBlurhashValid(blurhash);
    if (!validation.result) {
      log("INFO", "AssetImage", "decodeBlurhashToDataURL", `Skipping invalid blurhash: ${validation.errorReason}`);
      return undefined;
    }

    // Decode blurhash to pixel data (2x2 for absolute minimal size)
    // For blur placeholders, very small dimensions are sufficient
    const width = 2;
    const height = 2;
    const pixels = decode(blurhash, width, height);

    // Create canvas and draw pixels
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      throw new Error("Failed to get canvas context");
    }

    // Create ImageData from pixels and draw to canvas
    const imageData = ctx.createImageData(width, height);
    imageData.data.set(pixels);
    ctx.putImageData(imageData, 0, 0);

    // PNG is typically smaller than JPEG for very small images
    return canvas.toDataURL("image/png");
  } catch (error) {
    log("ERROR", "AssetImage", "decodeBlurhashToDataURL", "Failed to decode blurhash", error);
    return undefined;
  }
}

// Whether the set the images are in is for one item, so their names leave out its title
const SingleItemSetContext = createContext(false);

// isSingleItemSet is whether the images are for only one item, not counting a collection's own images
export function isSingleItemSet(images: ImageFile[]) {
  return (
    new Set(images.filter((image) => !image.type.startsWith("collection")).map((image) => image.item_tmdb_id)).size <= 1
  );
}

// SingleItemSet tells the images in it whether their set is for only one item
export function SingleItemSet({ images, children }: { images: ImageFile[]; children: React.ReactNode }) {
  return <SingleItemSetContext.Provider value={isSingleItemSet(images)}>{children}</SingleItemSetContext.Provider>;
}

export function AssetImage({
  image,
  imageType,
  aspect = "poster",
  className,
  imageClassName,
  priority = false,
  matchedToItem = false,
  includedItems,
  frame = true,
  frameClassName,
  captions = true,
}: AssetImageProps) {
  const [imageLoaded, setImageLoaded] = useState(false);
  const [imageError, setImageError] = useState(false);

  const showDateModified = useUserPreferencesStore((state) => state.showDateModified);
  const showImageName = useUserPreferencesStore((state) => state.showImageName);
  const singleItemSet = useContext(SingleItemSetContext);

  // The image full screen with its details, opened by double clicking it
  const [showViewer, setShowViewer] = useState(false);
  // The copy of the image the page shows, which the full screen image starts with
  const cardImageRef = useRef<HTMLImageElement>(null);
  const [viewerThumb, setViewerThumb] = useState("");

  // Decode blurhash string to data URL client-side
  const blurDataURL = useMemo(() => {
    const blurhash = typeof image === "object" && "blurhash" in image ? image.blurhash : undefined;
    if (!blurhash) return undefined;
    return decodeBlurhashToDataURL(blurhash);
  }, [image]);

  let imageSrc = "";
  if (imageType === "url") {
    imageSrc = image as string;
  } else if (imageType === "mediux") {
    const mediuxImage = image as ImageFile;
    imageSrc = mediuxImageURL(
      mediuxImage,
      undefined,
      includedItems?.[mediuxImage.item_tmdb_id]?.media_item?.library_title
    );
  } else if (imageType === "item") {
    imageSrc = `/api/images/media/item?rating_key=${(image as MediaItem).rating_key}&image_type=${aspect}`;
  } else if (imageType === "collection") {
    imageSrc = `/api/images/media/collection?rating_key=${(image as CollectionItem).rating_key}&image_type=${aspect}&index=${(image as CollectionItem).index}`;
  }

  const handleDoubleClick = () => {
    if (imageType !== "mediux") return;
    setViewerThumb(cardImageRef.current?.currentSrc || resizedImage(imageSrc, 640));
    setShowViewer(true);
  };

  const handleDownloadClick = async () => {
    if (imageType !== "mediux") return;
    if (!isMediuxImage(image)) return;
    if (!includedItems?.[image.item_tmdb_id]?.media_item?.rating_key) return;

    const downloadName = imageDownloadName(image, includedItems[image.item_tmdb_id].media_item.title);

    toast.loading(`Downloading ${downloadName}...`, { id: "download", duration: 4000 });
    try {
      const resp = await downloadImageFileForMediaItem(
        image,
        includedItems[image.item_tmdb_id].media_item,
        downloadName
      );
      if (resp.status === "error") {
        throw new Error(resp.error?.message || "Unknown error");
      }
      toast.success(`Downloaded ${downloadName} successfully!`, { id: "download", duration: 4000 });
    } catch (error) {
      toast.error(`Failed to download ${downloadName}: ${error instanceof Error ? error.message : "Unknown error"}`, {
        id: "download",
        duration: 4000,
      });
    }
  };

  const isMediuxImage = (img: AssetImageProps["image"]): img is ImageFile =>
    typeof img === "object" && img !== null && "type" in img;

  // The item's title, from MediUX when it isn't in the library
  const includedItem = isMediuxImage(image) ? includedItems?.[image.item_tmdb_id] : undefined;
  const itemTitle = includedItem?.media_item?.title || includedItem?.mediux_info?.title || "";
  const itemInLibrary = !!includedItem?.media_item?.rating_key;

  const imageContent = (
    <>
      {!imageError ? (
        <img
          ref={cardImageRef}
          src={resizedImage(imageSrc, 640)}
          srcSet={resizedSrcSet(imageSrc)}
          alt={typeof image === "string" ? `${image} ${aspect}` : "id" in image ? image.id : ""}
          sizes={getImageSizes(aspect)}
          className={cn(
            // Logos show whole, on a dark background for their see-through parts
            "absolute inset-0 size-full",
            aspect === "logo" ? "object-contain p-[6%]" : "object-cover",
            "border border-transparent hover:border-primary-dynamic/30",
            "rounded-sm",
            "transition-all duration-300",
            imageClassName
          )}
          loading={priority ? "eager" : "lazy"}
          fetchPriority={priority ? "high" : undefined}
          decoding="async"
          draggable={false}
          style={{
            userSelect: "none",
            // The blurred preview shows until the image loads
            ...(blurDataURL && !imageLoaded
              ? { backgroundImage: `url(${blurDataURL})`, backgroundSize: "cover", backgroundPosition: "center" }
              : undefined),
          }}
          onLoad={() => setImageLoaded(true)}
          onError={() => setImageError(true)}
        />
      ) : (
        <div
          className={cn(
            "flex items-center justify-center w-full h-full bg-muted text-muted-foreground",
            getAspectRatioClass(aspect)
          )}
        >
          <div className="flex flex-col items-center">
            <span className="text-xs">No Image Available</span>
            <img
              src="/aura_logo.svg"
              alt="aura Logo"
              width={40}
              height={40}
              className="mt-1 opacity-70"
              draggable={false}
            />
          </div>

          <Skeleton className={cn("absolute inset-0 rounded-md animate-pulse", getAspectRatioClass(aspect))} />
        </div>
      )}
      {/* Overlay that fades out when image loads, revealing the sharp image underneath */}
      {blurDataURL && !imageLoaded && !imageError && (
        <Skeleton className={cn("absolute inset-0 rounded-md animate-pulse", getAspectRatioClass(aspect))} />
      )}
    </>
  );

  const canShowViewer = imageType === "mediux" && isMediuxImage(image) && !!includedItem;

  return (
    <div className={className}>
      <div
        className={cn(
          "relative overflow-hidden transition-all duration-300 group",
          frame && "rounded-md border border-primary-dynamic/40 hover:border-primary-dynamic",
          aspect === "logo" && "bg-neutral-900",
          getAspectRatioClass(aspect),
          frameClassName
        )}
        onDoubleClick={
          matchedToItem &&
          imageType === "mediux" &&
          includedItems &&
          isMediuxImage(image) &&
          includedItems[image.item_tmdb_id] &&
          !image.type.startsWith("collection")
            ? handleDoubleClick
            : undefined
        }
      >
        {imageContent}
      </div>
      {canShowViewer && showViewer && (
        <ImageViewer
          image={image as ImageFile}
          // The thumbnail the page already shows, then the full quality one once it loads
          thumbSrc={viewerThumb}
          src={mediuxImageURL(image as ImageFile, "original", includedItem?.media_item?.library_title)}
          aspect={aspect}
          itemTitle={itemTitle}
          onDownload={itemInLibrary ? () => void handleDownloadClick() : undefined}
          onClose={() => setShowViewer(false)}
        />
      )}
      {captions && imageType === "mediux" && showImageName && isMediuxImage(image) && (
        <div className="mt-1 w-full text-center text-xs break-words text-white/80">
          {imageName(image, singleItemSet ? "" : itemTitle)}
        </div>
      )}
      {captions && imageType === "mediux" && showDateModified && (
        <div className="mt-1 text-xs text-white/80 text-center w-full">
          {typeof image === "object" && "modified" in image ? formatDateAndTime(image.modified) : ""}
        </div>
      )}
    </div>
  );
}

// The image's name, like Alien · Poster, or S1 · E8 Titlecard · The episode's title
function imageName(image: ImageFile, itemTitle: string) {
  const episodeTitle = image.type === "titlecard" ? image.title : "";
  return [itemTitle, imageTypeLabel(image), episodeTitle].filter(Boolean).join(" · ");
}

// What the image is, like Season 2 Poster
function imageTypeLabel(image: ImageFile) {
  switch (image.type) {
    case "poster":
      return "Poster";
    case "backdrop":
      return "Backdrop";
    case "logo":
      return "Logo";
    case "square_art":
      return "Square Art";
    case "thumb":
      return "Thumb";
    case "season_poster":
    case "season_backdrop": {
      const kind = image.type === "season_poster" ? "Poster" : "Backdrop";
      if (image.season_number === 0) return `Specials ${kind}`;
      return image.season_number !== undefined ? `Season ${image.season_number} ${kind}` : `Season ${kind}`;
    }
    case "titlecard":
      return `S${image.season_number} · E${image.episode_number} Titlecard`;
    case "collection_poster":
      return "Collection Poster";
    case "collection_backdrop":
      return "Collection Backdrop";
    case "collection_logo":
      return "Collection Logo";
    case "collection_square_art":
      return "Collection Square Art";
    default:
      return "Image";
  }
}

// The name a downloaded image is saved with
function imageDownloadName(image: ImageFile, itemTitle: string) {
  switch (image.type) {
    case "poster":
      return `${itemTitle} Poster`;
    case "backdrop":
      return `${itemTitle} Backdrop`;
    case "logo":
      return `${itemTitle} Logo`;
    case "square_art":
      return `${itemTitle} Square Art`;
    case "thumb":
      return `${itemTitle} Thumb`;
    case "season_poster":
    case "season_backdrop": {
      const kind = image.type === "season_poster" ? "Poster" : "Backdrop";
      if (image.season_number === undefined) return `Image_${image.id}`;
      return image.season_number === 0
        ? `${itemTitle} Specials ${kind}`
        : `${itemTitle} Season ${image.season_number} ${kind}`;
    }
    case "titlecard":
      return image.title
        ? `${itemTitle} S${image.season_number}E${image.episode_number} Titlecard`
        : `Image_${image.id}`;
    default:
      return `Image_${image.id}`;
  }
}

// ImageViewer is the image full screen, with its details and actions in a bar under it
function ImageViewer({
  image,
  thumbSrc,
  src,
  aspect,
  itemTitle,
  onDownload,
  onClose,
}: {
  image: ImageFile;
  thumbSrc: string; // Shown at once, as the page already has it
  src: string; // The full quality image
  aspect: AspectRatio;
  itemTitle: string;
  onDownload?: () => void;
  onClose: () => void;
}) {
  const [copied, setCopied] = useState(false);
  const [fullLoaded, setFullLoaded] = useState(false);

  const episodeTitle = image.type === "titlecard" ? image.title : "";
  const modified = image.modified ? formatDateAndTime(image.modified) : "";
  const chips = [
    image.width && image.height ? `${image.width} × ${image.height}` : "",
    image.extension ? image.extension.replace(/^\./, "").toUpperCase() : "",
    image.file_size ? formatDownloadSize(image.file_size) : "",
    image.language,
  ].filter(Boolean);

  const copyURL = async (within: HTMLElement) => {
    if (!image.original_url) return;
    try {
      await copyText(image.original_url, within);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      toast.error("Could not copy the image URL");
    }
  };

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent
        className="top-0 left-0 flex h-dvh w-screen max-w-none translate-x-0 translate-y-0 flex-col gap-0 rounded-none border-0 bg-background p-0 text-white sm:max-w-none [&>button:last-child]:z-10 [&>button:last-child]:rounded-full [&>button:last-child]:bg-black/60 [&>button:last-child]:p-1.5 [&>button:last-child]:text-white"
        // A double click inside doesn't reach the image under it
        onDoubleClick={(e) => e.stopPropagation()}
      >
        {/* The image as big as fits, the thumbnail shown until the full one loads. Clicking around it closes. */}
        <div className="relative flex min-h-0 flex-1 items-center justify-center px-10 py-8 sm:p-6" onClick={onClose}>
          <img
            src={fullLoaded ? src : thumbSrc}
            alt={imageName(image, itemTitle)}
            className={cn(
              "max-h-full max-w-full rounded-md object-contain",
              // A logo shows on the window's own background, with no box around it
              aspect !== "logo" && "shadow-2xl"
            )}
            onClick={(e) => e.stopPropagation()}
          />
          {/* Loads the full image out of sight, then it takes the thumbnail's place */}
          {!fullLoaded && <img src={src} alt="" className="hidden" onLoad={() => setFullLoaded(true)} />}
        </div>

        {/* Its details and actions */}
        <div className="flex flex-col gap-3 border-t border-white/10 bg-black/40 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-6 sm:py-4">
          <div className="flex min-w-0 flex-col gap-1.5">
            <div className="min-w-0">
              <div className="text-xs font-medium uppercase tracking-wider text-white/60">{imageTypeLabel(image)}</div>
              <DialogTitle className="text-base font-semibold leading-tight sm:text-lg">
                {[itemTitle, episodeTitle].filter(Boolean).join(" · ") || imageTypeLabel(image)}
              </DialogTitle>
              <DialogDescription className="sr-only">The image from MediUX with its details</DialogDescription>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              {chips.map((chip) => (
                <span
                  key={chip}
                  className="rounded-full bg-white/10 px-2 py-0.5 text-xs font-medium tabular-nums ring-1 ring-white/15"
                >
                  {chip}
                </span>
              ))}
              {modified && <span className="text-xs whitespace-nowrap text-white/60">Modified {modified}</span>}
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            {/* Copies the full quality image on MediUX */}
            {image.original_url && (
              <button
                type="button"
                className="flex h-9 cursor-pointer items-center justify-center gap-1.5 rounded-md bg-white/10 px-3 text-sm text-white/90 ring-1 ring-white/15 transition-colors hover:bg-white/20 hover:text-white"
                onClick={(e) => void copyURL(e.currentTarget.parentElement ?? e.currentTarget)}
              >
                {copied ? <Check className="size-4" /> : <Link2 className="size-4" />}
                {copied ? "Copied" : "Copy URL"}
              </button>
            )}
            {onDownload && (
              <button
                type="button"
                title="Download this image to your media server"
                className="flex h-9 flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-md bg-[var(--primary-dynamic)] px-4 text-sm font-semibold text-primary-foreground transition-colors hover:bg-[var(--primary-dynamic)]/90 sm:flex-none"
                onClick={onDownload}
              >
                <Download className="size-4" />
                Download
              </button>
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
