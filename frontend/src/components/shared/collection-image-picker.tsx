import { AssetImage } from "@/components/shared/asset-image";
import { type TaskStatus, TypeChipIcon } from "@/components/shared/download-modal";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

import { cn } from "@/lib/cn";
import type { AspectRatio } from "@/lib/image-sizes";

import type { ImageFile } from "@/types/media-and-posters/sets";

// The aspect each collection image is shown in
const ASPECTS: Record<string, AspectRatio> = {
  collection_poster: "poster",
  collection_backdrop: "backdrop",
  collection_logo: "logo",
  collection_square_art: "square",
};

// On desktop, widths that give every aspect the same height
const WIDTHS: Record<AspectRatio, string> = {
  poster: "sm:w-16",
  square: "sm:w-24",
  backdrop: "sm:w-[10.65rem]",
  thumb: "sm:w-[10.65rem]",
  titlecard: "sm:w-[10.65rem]",
  logo: "sm:w-[10.65rem]",
  album: "sm:w-24",
};

// The same, half again as tall, for a window with room
const LARGE_WIDTHS: Record<AspectRatio, string> = {
  poster: "sm:w-24",
  square: "sm:w-36",
  backdrop: "sm:w-64",
  thumb: "sm:w-64",
  titlecard: "sm:w-64",
  logo: "sm:w-64",
  album: "sm:w-36",
};

// On a phone, two rows: poster and backdrop, then square art and logo. The columns are 3:8, so a 2:3 poster
// lines up with a 16:9 backdrop, and a square with an 8:3 logo.
const PHONE_CELLS: Record<string, string> = {
  collection_poster: "max-sm:col-start-1 max-sm:row-start-1",
  collection_backdrop: "max-sm:col-start-2 max-sm:row-start-1",
  collection_square_art: "max-sm:col-start-1 max-sm:row-start-2",
  collection_logo: "max-sm:col-start-2 max-sm:row-start-2",
};

// The order collection images are shown in
export const COLLECTION_IMAGE_ORDER = [
  "collection_poster",
  "collection_backdrop",
  "collection_square_art",
  "collection_logo",
];

export interface CollectionImageChoice {
  type: string;
  label: string;
  image: Omit<ImageFile, "type">;
  status?: TaskStatus;
  note?: string; // Shown under the label, like Saved
  noteTone?: "green" | "primary";
  disabledReason?: string; // Why it can't be picked
  help?: string; // Shown on hover
}

// CollectionImagePicker is a collection's images at the same height, picked by clicking them. One row on desktop, two on a phone.
export function CollectionImagePicker({
  choices,
  selected,
  onToggle,
  disabled,
  large = false,
}: {
  choices: CollectionImageChoice[];
  selected: string[];
  onToggle: (type: string) => void;
  disabled?: boolean;
  large?: boolean; // Bigger images that wrap instead of scrolling
}) {
  return (
    <div
      className={cn(
        "grid grid-cols-[3fr_8fr] items-start gap-x-3 gap-y-2 pt-1 pb-2 sm:-mx-1 sm:flex sm:px-1",
        large ? "sm:flex-wrap sm:gap-x-4 sm:gap-y-3" : "sm:overflow-x-auto"
      )}
    >
      {[...choices]
        .sort((a, b) => COLLECTION_IMAGE_ORDER.indexOf(a.type) - COLLECTION_IMAGE_ORDER.indexOf(b.type))
        .map(({ type, label, image, status, note, noteTone = "green", disabledReason, help }) => {
          const checked = selected.includes(type);
          const aspect = ASPECTS[type] ?? "poster";
          const isDisabled = disabled || !!disabledReason;
          const tile = (
            <button
              key={type}
              type="button"
              aria-pressed={checked}
              aria-label={label}
              title={disabledReason ? undefined : help}
              disabled={isDisabled}
              onClick={() => onToggle(type)}
              className={cn(
                "group flex min-w-0 shrink-0 flex-col items-center gap-1.5 outline-none",
                PHONE_CELLS[type],
                isDisabled ? "cursor-not-allowed" : "cursor-pointer"
              )}
            >
              <span
                className={cn(
                  "block w-full overflow-hidden rounded-lg shadow-md shadow-black/30 ring-2 transition",
                  (large ? LARGE_WIDTHS : WIDTHS)[aspect],
                  status === "completed"
                    ? "ring-green-500"
                    : status === "failed"
                      ? "ring-red-500"
                      : checked
                        ? "ring-[var(--primary-dynamic)]"
                        : "opacity-45 ring-transparent group-hover:opacity-80 group-focus-visible:ring-ring",
                  disabledReason && "opacity-30 group-hover:opacity-30",
                  status === "in-progress" && "animate-pulse"
                )}
              >
                <AssetImage
                  image={image as ImageFile}
                  imageType="mediux"
                  aspect={aspect}
                  className="w-full"
                  frameClassName={aspect === "logo" ? "max-sm:aspect-[8/3]" : undefined}
                  frame={false}
                />
              </span>
              <span
                className={cn(
                  "flex items-center gap-1 text-xs font-medium whitespace-nowrap",
                  checked || status ? "text-foreground" : "text-muted-foreground"
                )}
              >
                <TypeChipIcon status={status} checked={checked} />
                {label}
              </span>
              {note && (
                <span
                  className={cn(
                    "-mt-1 text-[11px] whitespace-nowrap",
                    noteTone === "green" ? "text-green-400" : "text-[var(--primary-dynamic)]"
                  )}
                >
                  {note}
                </span>
              )}
            </button>
          );
          if (!disabledReason) return tile;
          return (
            <Tooltip key={type}>
              <TooltipTrigger asChild>
                <span tabIndex={0} className={cn("min-w-0 shrink-0", PHONE_CELLS[type])}>
                  {tile}
                </span>
              </TooltipTrigger>
              <TooltipContent>{disabledReason}</TooltipContent>
            </Tooltip>
          );
        })}
    </div>
  );
}
