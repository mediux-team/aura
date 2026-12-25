import { ArrowRight, Maximize2 } from "lucide-react";

import { useState } from "react";

import { AssetImage } from "@/components/shared/asset-image";
import { SegmentedControl } from "@/components/shared/filter-panel";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";

import { cn } from "@/lib/cn";
import { type AspectRatio, getAspectRatioClass } from "@/lib/image-sizes";
import { mediuxImageURL } from "@/lib/mediux-image-url";
import { useOnboardingStore } from "@/lib/stores/global-store-onboarding";
import { useDownloadWindowStore } from "@/lib/stores/page-store-download-window";

import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";
import type { ImageFile } from "@/types/media-and-posters/sets";

// imageAspect is the shape an image type is shown in
export const imageAspect = (type: string): AspectRatio => {
  switch (type) {
    case "backdrop":
    case "season_backdrop":
    case "collection_backdrop":
      return "backdrop";
    case "thumb":
      return "thumb";
    case "titlecard":
      return "titlecard";
    case "logo":
    case "collection_logo":
      return "logo";
    case "square_art":
    case "collection_square_art":
      return "square";
    default:
      return "poster";
  }
};

// The media server types without a place for an image type, the same as MediaServerTakesImage in aura
const NOT_ON_SERVER: Record<string, string[]> = {
  square_art: ["Emby", "Jellyfin", "Silo", "Tofa"],
  collection_square_art: ["Emby", "Jellyfin", "Silo", "Tofa"],
  thumb: ["Plex", "Silo", "Tofa"],
  season_backdrop: ["Tofa"],
  collection_logo: ["Silo", "Tofa"],
};

// serverTakesImage is whether the media server type has a place for the image type
export const serverTakesImage = (serverType: string, type: string) => !NOT_ON_SERVER[type]?.includes(serverType);

// currentImageURL is the image an item has now where this one goes, empty when it has no place for it
export const currentImageURL = (item: MediaItem, image: ImageFile, cacheBust: number) => {
  const season = item.series?.seasons?.find((s) => s.season_number === image.season_number);
  let key: string | undefined = item.rating_key;
  let type: string = image.type;
  switch (image.type) {
    case "season_poster":
      key = season?.rating_key;
      type = "poster";
      break;
    case "season_backdrop":
      key = season?.rating_key;
      type = "backdrop";
      break;
    case "titlecard":
      key = season?.episodes?.find((e) => e.episode_number === image.episode_number)?.rating_key;
      type = "thumb";
      break;
  }
  if (!key) return "";
  const params = new URLSearchParams({
    rating_key: item.rating_key,
    image_rating_key: key,
    image_type: type,
    cb: String(cacheBust),
  });
  return `/api/images/media/item?${params.toString()}`;
};

// currentCollectionImageURL is the image a collection has now, empty for one aura creates on download
export const currentCollectionImageURL = (ratingKey: string, type: string, cacheBust: number) => {
  if (!ratingKey) return "";
  const params = new URLSearchParams({
    rating_key: ratingKey,
    image_type: type.replace("collection_", ""),
    cb: String(cacheBust),
  });
  return `/api/images/media/collection?${params.toString()}`;
};

// CompareSwitch picks between only the new images and each beside the current one, the same for every download window
export function CompareSwitch() {
  const compare = useDownloadWindowStore((state) => state.compareImages);
  const setCompare = useDownloadWindowStore((state) => state.setCompareImages);
  return (
    <SegmentedControl
      ariaLabel="Images to show"
      className="w-44"
      value={compare ? "compare" : "new"}
      onChange={(value) => setCompare(value === "compare")}
      options={[
        { value: "new", label: "New" },
        { value: "compare", label: "Compare" },
      ]}
    />
  );
}

// useNoCurrentText is why there's no current image to show, and whether the server has a place for the type
const useNoCurrentText = (type: string, otherServerType?: string) => {
  const mainServerType = useOnboardingStore((state) => state.status?.current_setup?.media_server?.type) ?? "";
  const serverType = otherServerType ?? mainServerType;
  const unused = !serverTakesImage(serverType, type);
  return { unused, text: unused ? `Not used by ${serverType}` : "No image now" };
};

// CurrentImage is the image on the media server now, or why there's none
function CurrentImage({ type, src, serverType }: { type: string; src: string; serverType?: string }) {
  const aspect = imageAspect(type);
  const { unused, text } = useNoCurrentText(type, serverType);
  const missing = (
    <span className="flex size-full items-center justify-center bg-muted/40 p-2 text-center text-[11px] text-muted-foreground">
      {text}
    </span>
  );
  if (!src || unused) {
    return <div className={cn("overflow-hidden rounded-md border", getAspectRatioClass(aspect))}>{missing}</div>;
  }
  return (
    <AssetImage
      key={src}
      image={src}
      imageType="url"
      aspect={aspect}
      className="w-full"
      frameClassName="border-border"
      missing={missing}
    />
  );
}

// CompareTile is the image on the media server now beside the one that would replace it
export function CompareTile({
  image,
  currentSrc,
  title,
  creator,
  libraryTitle,
  on,
  onToggle,
  toggleLabel,
  toggleTitle,
  label,
  serverType,
  nowLabel = "Now",
  newLabel = "New",
}: {
  image: ImageFile;
  currentSrc: string; // The image on the media server now, empty when there's none to show
  title: string; // What the image is, for the larger view
  creator: string;
  libraryTitle?: string;
  on: boolean; // Whether the image downloads, faded when it doesn't
  onToggle?: () => void; // Picks or unpicks the image
  toggleLabel?: string;
  toggleTitle?: string;
  label?: string;
  serverType?: string; // The type of the media server the current image is on, the main one without it
  nowLabel?: string;
  newLabel?: string;
}) {
  const [larger, setLarger] = useState(false);
  const content = (
    <>
      <span className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-x-1.5 gap-y-0.5">
        <CurrentImage type={image.type} src={currentSrc} serverType={serverType} />
        <ArrowRight className="h-4 w-4 text-muted-foreground" />
        <AssetImage
          image={image}
          imageType="mediux"
          aspect={imageAspect(image.type)}
          className="w-full"
          frameClassName="border-primary-dynamic"
          captions={false}
        />
        <span className="text-[11px] text-muted-foreground">{nowLabel}</span>
        <span />
        <span className="text-[11px] font-medium text-foreground/80">{newLabel}</span>
      </span>
      {label && (
        <span className="block truncate text-[11px] text-muted-foreground" title={label}>
          {label}
        </span>
      )}
    </>
  );
  return (
    <div className={cn("relative min-w-0 transition-opacity", !on && "opacity-25 grayscale")}>
      {onToggle ? (
        <button
          type="button"
          aria-pressed={on}
          aria-label={toggleLabel}
          title={toggleTitle}
          className="block w-full cursor-pointer rounded-md text-left outline-none focus-visible:ring-2 focus-visible:ring-[var(--primary-dynamic)]"
          onClick={onToggle}
        >
          {content}
        </button>
      ) : (
        content
      )}
      {/* Not on a phone, where the images are already about as large as they get */}
      <button
        type="button"
        aria-label={`Compare ${title} larger`}
        title="Compare larger"
        className="absolute top-1.5 right-1.5 flex size-7 max-sm:hidden cursor-pointer items-center justify-center rounded-full bg-black/70 text-white ring-1 ring-white/15 hover:bg-black/90"
        onClick={() => setLarger(true)}
      >
        <Maximize2 className="h-3.5 w-3.5" />
      </button>
      {larger && (
        <LargerCompare
          image={image}
          currentSrc={currentSrc}
          title={title}
          creator={creator}
          libraryTitle={libraryTitle}
          serverType={serverType}
          nowLabel={nowLabel === "Now" ? "Now on your media server" : nowLabel}
          newLabel={newLabel}
          onClose={() => setLarger(false)}
        />
      )}
    </div>
  );
}

// LargerCompare shows both images nearly full size, on top of the window
function LargerCompare({
  image,
  currentSrc,
  title,
  creator,
  libraryTitle,
  serverType,
  nowLabel,
  newLabel,
  onClose,
}: {
  image: ImageFile;
  currentSrc: string;
  title: string;
  creator: string;
  libraryTitle?: string;
  serverType?: string;
  nowLabel: string;
  newLabel: string;
  onClose: () => void;
}) {
  const aspect = imageAspect(image.type);
  const tall = aspect === "poster" || aspect === "square";
  const { unused, text } = useNoCurrentText(image.type, serverType);
  const [failed, setFailed] = useState(false);
  const frameClass = cn(
    "w-full overflow-hidden rounded-md",
    getAspectRatioClass(aspect),
    aspect === "logo" && "bg-neutral-900"
  );
  const imageClass = cn("size-full", aspect === "logo" ? "object-contain p-[6%]" : "object-cover");
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent
        className={cn(
          "flex max-h-[96dvh] w-[96vw] flex-col gap-3 overflow-y-auto p-3 sm:p-4",
          // As wide as two images that fit the screen's height
          aspect === "poster" && "sm:max-w-[min(96vw,calc((92dvh-7rem)*4/3))]",
          aspect === "square" && "sm:max-w-[min(96vw,1100px)]",
          !tall && "sm:max-w-[min(96vw,1700px)]"
        )}
      >
        <DialogTitle className="truncate pr-8 text-sm font-medium sm:text-base">{title}</DialogTitle>
        <DialogDescription className="sr-only">
          The image on your media server now, and the one that would replace it
        </DialogDescription>
        {/* Wide images go under each other on a phone */}
        <div className={cn("grid gap-3", tall ? "grid-cols-2" : "sm:grid-cols-2")}>
          <figure className="min-w-0">
            <div className={frameClass}>
              {currentSrc && !failed && !unused ? (
                <img src={currentSrc} alt="Now" className={imageClass} onError={() => setFailed(true)} />
              ) : (
                <span className="flex size-full items-center justify-center bg-muted/40 text-sm text-muted-foreground">
                  {text}
                </span>
              )}
            </div>
            <figcaption className="mt-1 text-xs text-muted-foreground">{nowLabel}</figcaption>
          </figure>
          <figure className="min-w-0">
            <div className={frameClass}>
              <img src={mediuxImageURL(image, "original", libraryTitle)} alt={newLabel} className={imageClass} />
            </div>
            <figcaption className="mt-1 text-xs font-medium">
              {[newLabel, creator].filter(Boolean).join(" · ")}
            </figcaption>
          </figure>
        </div>
      </DialogContent>
    </Dialog>
  );
}
