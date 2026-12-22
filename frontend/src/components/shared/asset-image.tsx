import type { CollectionItem } from "@/app/collections/page";
import { formatDateAndTime } from "@/helper/format-date-last-updates";
import { formatDownloadSize } from "@/helper/format-download-size";
import { downloadImageFileForMediaItem } from "@/services/downloads/download-image";
import { decode, isBlurhashValid } from "blurhash";
import { Check, ChevronLeft, ChevronRight, Download, Link2 } from "lucide-react";
import { toast } from "sonner";

import { createContext, useContext, useEffect, useId, useMemo, useRef, useState } from "react";

import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";

import { cn } from "@/lib/cn";
import { copyText } from "@/lib/copy-text";
import { type AspectRatio, getAspectRatioClass, getImageSizes, resizedImage, resizedSrcSet } from "@/lib/image-sizes";
import { log } from "@/lib/logger";
import { mediuxImageURL } from "@/lib/mediux-image-url";
import { posterKey } from "@/lib/poster-key";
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
  missing?: React.ReactNode; // Shown when the image can't be loaded, instead of No Image Available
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

// SingleItemSet tells the images in it whether their set is for only one item. Their viewer steps through them.
export function SingleItemSet({ images, children }: { images: ImageFile[]; children: React.ReactNode }) {
  return (
    <SingleItemSetContext.Provider value={isSingleItemSet(images)}>
      <ViewerGroup images={images}>{children}</ViewerGroup>
    </SingleItemSetContext.Provider>
  );
}

// An image that opens in the viewer, and what the viewer shows for it
interface ViewerEntry {
  key: string;
  element: HTMLElement | null;
  image: ImageFile;
  aspect: AspectRatio;
  itemTitle: string;
  src: string;
  thumb: () => string; // The copy the page already shows
  onDownload?: () => void;
  includedItems?: { [key: string]: IncludedItem };
}

// Whether the item in the library has the titlecard's episode
function hasTitlecardEpisode(image: ImageFile, includedItems: { [key: string]: IncludedItem }) {
  const season = includedItems[image.item_tmdb_id]?.media_item?.series?.seasons?.find(
    (s) => s.season_number === image.season_number
  );
  return !!season?.episodes?.some((e) => e.episode_number === image.episode_number);
}

// Titlecards from the latest season and episode back, specials last
function byLatestEpisode(a: ImageFile, b: ImageFile) {
  const seasonA = a.season_number || Number.MIN_SAFE_INTEGER;
  const seasonB = b.season_number || Number.MIN_SAFE_INTEGER;
  if (seasonA !== seasonB) return seasonB - seasonA;
  return (b.episode_number ?? 0) - (a.episode_number ?? 0);
}

// What the viewer shows for a titlecard the page doesn't
function titlecardEntry(image: ImageFile, includedItems: { [key: string]: IncludedItem }): ViewerEntry {
  const item = includedItems[image.item_tmdb_id];
  const library = item?.media_item?.library_title;
  return {
    key: `titlecard-${image.id}`,
    element: null,
    image,
    aspect: "titlecard",
    itemTitle: item?.media_item?.title || item?.mediux_info?.title || "",
    src: mediuxImageURL(image, "original", library),
    thumb: () => resizedImage(mediuxImageURL(image, undefined, library), 640),
    onDownload: item?.media_item?.rating_key ? () => void downloadToItem(image, includedItems) : undefined,
    includedItems,
  };
}

const ViewerGroupContext = createContext<{
  register: (key: string, entry: React.RefObject<ViewerEntry | null>) => () => void;
  open: (key: string) => void;
} | null>(null);

// ViewerGroup opens one viewer for the images in it, which goes to the image before or after.
// Every titlecard of an episode the item has comes after the other images, as the page shows only some.
function ViewerGroup({ images, children }: { images: ImageFile[]; children: React.ReactNode }) {
  const entries = useRef(new Map<string, React.RefObject<ViewerEntry | null>>());
  // The images in page order when the viewer opened, and which one it shows
  const [viewer, setViewer] = useState<{ list: ViewerEntry[]; index: number; direction: number; thumb: string } | null>(
    null
  );

  const group = useMemo(
    () => ({
      register: (key: string, entry: React.RefObject<ViewerEntry | null>) => {
        entries.current.set(key, entry);
        return () => {
          entries.current.delete(key);
        };
      },
      open: (key: string) => {
        // The images that show on the page, in the order they're in
        const onPage = [...entries.current.values()]
          .map((entry) => entry.current)
          .filter(
            (entry): entry is ViewerEntry => !!entry?.element?.isConnected && entry.element.getClientRects().length > 0
          )
          .sort((a, b) => (a.element!.compareDocumentPosition(b.element!) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1));
        const opened = onPage.find((entry) => entry.key === key);
        if (!opened) return;

        // Then all the titlecards, using the page's copy where it has one
        const included = opened.includedItems;
        const titlecards = included
          ? images
              .filter((image) => image.type === "titlecard" && hasTitlecardEpisode(image, included))
              .sort(byLatestEpisode)
              .map((image) => onPage.find((entry) => entry.image.id === image.id) ?? titlecardEntry(image, included))
          : [];
        const list = titlecards.length
          ? [...onPage.filter((entry) => entry.image.type !== "titlecard"), ...titlecards]
          : onPage;
        const index = list.findIndex((entry) => entry.image.id === opened.image.id);
        if (index < 0) return;
        setViewer({ list, index, direction: 0, thumb: list[index].thumb() });
      },
    }),
    [images]
  );

  const step = (by: number) =>
    setViewer((prev) => {
      if (!prev) return prev;
      const index = prev.index + by;
      if (index < 0 || index >= prev.list.length) return prev;
      return { ...prev, index, direction: by, thumb: prev.list[index].thumb() };
    });

  // Loads the images either side, so stepping to them is quick
  useEffect(() => {
    if (!viewer) return;
    for (const neighbor of [viewer.list[viewer.index - 1], viewer.list[viewer.index + 1]]) {
      if (neighbor) new Image().src = neighbor.src;
    }
  }, [viewer]);

  const current = viewer?.list[viewer.index];
  return (
    <ViewerGroupContext.Provider value={group}>
      {children}
      {viewer && current && (
        <ImageViewer
          image={current.image}
          thumbSrc={viewer.thumb}
          src={current.src}
          aspect={current.aspect}
          itemTitle={current.itemTitle}
          onDownload={current.onDownload}
          onClose={() => setViewer(null)}
          position={{ index: viewer.index, total: viewer.list.length }}
          direction={viewer.direction}
          onPrevious={viewer.index > 0 ? () => step(-1) : undefined}
          onNext={viewer.index < viewer.list.length - 1 ? () => step(1) : undefined}
        />
      )}
    </ViewerGroupContext.Provider>
  );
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
  missing,
  captions = true,
}: AssetImageProps) {
  const [imageLoaded, setImageLoaded] = useState(false);
  const [imageError, setImageError] = useState(false);

  const showDateModified = useUserPreferencesStore((state) => state.showDateModified);
  const showImageName = useUserPreferencesStore((state) => state.showImageName);
  const singleItemSet = useContext(SingleItemSetContext);

  // The image full screen with its details, opened by double clicking it. In a set, the set's viewer opens instead.
  const [showViewer, setShowViewer] = useState(false);
  const viewerGroup = useContext(ViewerGroupContext);
  const viewerKey = useId();
  const frameRef = useRef<HTMLDivElement>(null);
  const viewerEntry = useRef<ViewerEntry | null>(null);
  // The copy of the image the page shows, which the full screen image starts with
  const cardImageRef = useRef<HTMLImageElement>(null);
  const [viewerThumb, setViewerThumb] = useState("");

  // An image that's ready straight away, like after going back, shows without fading in
  const [mountedAt] = useState(() => performance.now());
  const [fadeIn, setFadeIn] = useState(true);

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

  // Lets the poster glide to and from the item's page
  const cardPosterKey =
    (imageType === "item" || imageType === "collection") && aspect === "poster"
      ? posterKey(imageType, (image as MediaItem | CollectionItem).rating_key)
      : undefined;

  const handleDoubleClick = () => {
    if (imageType !== "mediux") return;
    if (viewerGroup) {
      viewerGroup.open(viewerKey);
      return;
    }
    setViewerThumb(cardImageRef.current?.currentSrc || resizedImage(imageSrc, 640));
    setShowViewer(true);
  };

  const handleDownloadClick = async () => {
    if (imageType !== "mediux") return;
    if (!isMediuxImage(image) || !includedItems) return;
    await downloadToItem(image, includedItems);
  };

  const isMediuxImage = (img: AssetImageProps["image"]): img is ImageFile =>
    typeof img === "object" && img !== null && "type" in img;

  // The item's title, from MediUX when it isn't in the library
  const includedItem = isMediuxImage(image) ? includedItems?.[image.item_tmdb_id] : undefined;
  const itemTitle = includedItem?.media_item?.title || includedItem?.mediux_info?.title || "";
  const itemInLibrary = !!includedItem?.media_item?.rating_key;

  const imageContent = (
    <>
      {/* The blurred preview, under the image until it has faded in. A logo is see-through, so they fade together. */}
      {blurDataURL && !imageError && (
        <div
          aria-hidden
          className={cn(
            "absolute inset-0 rounded-sm bg-cover bg-center motion-reduce:transition-none",
            imageLoaded && "invisible",
            imageLoaded && aspect === "logo" && "opacity-0",
            fadeIn &&
              (aspect === "logo"
                ? "transition-[opacity,visibility] duration-300"
                : "transition-[visibility] delay-300 duration-0")
          )}
          style={{ backgroundImage: `url(${blurDataURL})` }}
        />
      )}
      {!imageError ? (
        <img
          ref={cardImageRef}
          data-artwork
          src={resizedImage(imageSrc, 640)}
          srcSet={resizedSrcSet(imageSrc)}
          alt={typeof image === "string" ? `${image} ${aspect}` : "id" in image ? image.id : ""}
          sizes={getImageSizes(aspect)}
          className={cn(
            // Logos show whole, on a dark background for their see-through parts
            "absolute inset-0 size-full",
            aspect === "logo" ? "object-contain p-[6%]" : "object-cover",
            "rounded-sm",
            fadeIn && "transition-opacity duration-300 ease-out motion-reduce:transition-none",
            !imageLoaded && "opacity-0",
            imageClassName
          )}
          loading={priority ? "eager" : "lazy"}
          fetchPriority={priority ? "high" : undefined}
          decoding="async"
          draggable={false}
          style={{ userSelect: "none" }}
          onLoad={() => {
            if (performance.now() - mountedAt < 100) setFadeIn(false);
            setImageLoaded(true);
          }}
          onError={() => setImageError(true)}
        />
      ) : missing !== undefined ? (
        missing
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
    </>
  );

  const canShowViewer = imageType === "mediux" && isMediuxImage(image) && !!includedItem;
  // Double clicking opens the viewer for images of an item, not the collection's own
  const opensViewer =
    matchedToItem &&
    imageType === "mediux" &&
    !!includedItems &&
    isMediuxImage(image) &&
    !!includedItems[image.item_tmdb_id] &&
    !image.type.startsWith("collection");

  // What the set's viewer shows for this image, kept current
  useEffect(() => {
    viewerEntry.current =
      opensViewer && canShowViewer
        ? {
            key: viewerKey,
            element: frameRef.current,
            image: image as ImageFile,
            aspect,
            itemTitle,
            src: mediuxImageURL(image as ImageFile, "original", includedItem?.media_item?.library_title),
            thumb: () => cardImageRef.current?.currentSrc || resizedImage(imageSrc, 640),
            onDownload: itemInLibrary ? () => void handleDownloadClick() : undefined,
            includedItems,
          }
        : null;
  });
  useEffect(() => viewerGroup?.register(viewerKey, viewerEntry), [viewerGroup, viewerKey]);

  return (
    <div className={className}>
      <div
        className={cn(
          "relative overflow-hidden group",
          frame && "rounded-md border border-primary-dynamic/40",
          aspect === "logo" && "bg-neutral-900",
          getAspectRatioClass(aspect),
          frameClassName
        )}
        ref={frameRef}
        data-poster={cardPosterKey}
        onDoubleClick={opensViewer ? handleDoubleClick : undefined}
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

// downloadToItem downloads the image to its item on the media server
async function downloadToItem(image: ImageFile, includedItems: { [key: string]: IncludedItem }) {
  const mediaItem = includedItems[image.item_tmdb_id]?.media_item;
  if (!mediaItem?.rating_key) return;

  const downloadName = imageDownloadName(image, mediaItem.title);
  const nameInText = imageDownloadName(image, `'${mediaItem.title}'`);

  toast.loading(`Downloading ${nameInText}...`, { id: "download", duration: 4000 });
  try {
    const resp = await downloadImageFileForMediaItem(image, mediaItem, downloadName);
    if (resp.status === "error") {
      throw new Error(resp.error?.message || "Unknown error");
    }
    toast.success(`Downloaded ${nameInText} successfully!`, { id: "download", duration: 4000 });
  } catch (error) {
    toast.error(`Failed to download ${nameInText}: ${error instanceof Error ? error.message : "Unknown error"}`, {
      id: "download",
      duration: 4000,
    });
  }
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

// The viewer's buttons to the image before and after, hidden at the ends
const viewerArrowClass = (side: string) =>
  cn(
    "absolute top-1/2 z-10 flex size-9 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full bg-black/60 text-white ring-1 ring-white/15 transition hover:bg-black/80 disabled:pointer-events-none disabled:opacity-0",
    side
  );

// ImageViewer is the image full screen, with its details and actions in a bar under it
function ImageViewer({
  image,
  thumbSrc,
  src,
  aspect,
  itemTitle,
  onDownload,
  onClose,
  position,
  direction = 0,
  onPrevious,
  onNext,
}: {
  image: ImageFile;
  thumbSrc: string; // Shown at once, as the page already has it
  src: string; // The full quality image
  aspect: AspectRatio;
  itemTitle: string;
  onDownload?: () => void;
  onClose: () => void;
  position?: { index: number; total: number }; // Where the image is in its set
  direction?: number; // Which way it stepped to this image, for the slide
  onPrevious?: () => void;
  onNext?: () => void;
}) {
  const [copied, setCopied] = useState(false);
  // The full image that has loaded, which takes the thumbnail's place
  const [loadedSrc, setLoadedSrc] = useState("");
  const fullLoaded = loadedSrc === src;
  // Where a swipe started, and whether the last touch was a swipe, not a tap to close
  const swipeStart = useRef<{ x: number; y: number } | null>(null);
  const swiped = useRef(false);

  // The arrow keys go to the image before or after
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "ArrowLeft") onPrevious?.();
      if (e.key === "ArrowRight") onNext?.();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onPrevious, onNext]);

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
        {/* Swiping goes to the image before or after */}
        <div
          className="relative flex min-h-0 flex-1 touch-pan-y items-center justify-center px-10 py-8 sm:px-16 sm:py-6"
          onClick={() => {
            if (swiped.current) swiped.current = false;
            else onClose();
          }}
          onPointerDown={(e) => {
            swipeStart.current = e.pointerType === "mouse" ? null : { x: e.clientX, y: e.clientY };
          }}
          onPointerUp={(e) => {
            const start = swipeStart.current;
            swipeStart.current = null;
            if (!start) return;
            const dx = e.clientX - start.x;
            if (Math.abs(dx) < 50 || Math.abs(dx) < Math.abs(e.clientY - start.y)) return;
            swiped.current = true;
            if (dx < 0) onNext?.();
            else onPrevious?.();
          }}
        >
          {/* Slides in from the side it came from */}
          <img
            key={image.id}
            src={fullLoaded ? src : thumbSrc}
            alt={imageName(image, itemTitle)}
            draggable={false}
            className={cn(
              "max-h-full max-w-full rounded-md object-contain animate-in fade-in duration-200 motion-reduce:animate-none",
              direction > 0 && "slide-in-from-right-8",
              direction < 0 && "slide-in-from-left-8",
              // A logo shows on the window's own background, with no box around it
              aspect !== "logo" && "shadow-2xl"
            )}
            onClick={(e) => e.stopPropagation()}
          />
          {/* Loads the full image out of sight, then it takes the thumbnail's place */}
          {!fullLoaded && <img key={src} src={src} alt="" className="hidden" onLoad={() => setLoadedSrc(src)} />}
          {position && position.total > 1 && (
            <>
              <button
                type="button"
                aria-label="Previous image"
                disabled={!onPrevious}
                className={viewerArrowClass("left-2 sm:left-4")}
                onClick={(e) => {
                  e.stopPropagation();
                  onPrevious?.();
                }}
              >
                <ChevronLeft className="size-5" />
              </button>
              <button
                type="button"
                aria-label="Next image"
                disabled={!onNext}
                className={viewerArrowClass("right-2 sm:right-4")}
                onClick={(e) => {
                  e.stopPropagation();
                  onNext?.();
                }}
              >
                <ChevronRight className="size-5" />
              </button>
            </>
          )}
        </div>

        {/* Its details and actions */}
        <div className="flex flex-col gap-3 border-t border-white/10 bg-black/40 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-6 sm:py-4">
          <div className="flex min-w-0 flex-col gap-1.5">
            <div className="min-w-0">
              <div className="text-xs font-medium uppercase tracking-wider text-white/60">
                {imageTypeLabel(image)}
                {position && position.total > 1 && (
                  <span className="ml-2 normal-case tracking-normal tabular-nums">
                    {position.index + 1} of {position.total}
                  </span>
                )}
              </div>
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
