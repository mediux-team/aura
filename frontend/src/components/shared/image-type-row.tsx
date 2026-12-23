import { makePlural } from "@/helper/make_plural";
import { Check, Minus } from "lucide-react";

import { chipClass } from "@/components/shared/filter-panel";

import { cn } from "@/lib/cn";

import type { TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS } from "@/types/ui-options";

export type ImageTypeStatus = {
  type: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS;
  label: string;
  saved: boolean; // A saved set or standalone image has it
  sets: number; // Sets with an image of the type for the item
  standalone: number; // Standalone images of the type
};

const statusTitle = ({ label, saved, sets, standalone }: ImageTypeStatus) => {
  const found = [
    ...(sets > 0 ? [`${sets} ${makePlural(sets, "set")}`] : []),
    ...(standalone > 0 ? [`${standalone} standalone ${makePlural(standalone, "image")}`] : []),
  ];
  return `${label}: ${saved ? "saved" : "not saved"}, ${found.length > 0 ? found.join(" and ") : "none found"}`;
};

// The image types an item can have, with a check on the saved ones and a dash on the missing ones. Clicking one only shows the sets that have it.
export function ImageTypeRow({
  types,
  value,
  onChange,
  className,
}: {
  types: ImageTypeStatus[];
  value: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS | "";
  onChange: (type: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS | "") => void;
  className?: string;
}) {
  // An item with nothing saved isn't missing anything
  const anySaved = types.some((status) => status.saved);
  return (
    <div
      role="group"
      aria-label="Image types"
      className={cn(
        "flex gap-1.5 sm:flex-wrap",
        // One row on a phone that slides, out to the edges of the screen
        "max-sm:-mx-4 max-sm:overflow-x-auto max-sm:px-4 scrollbar-hide max-sm:*:shrink-0",
        className
      )}
    >
      {types.map((status) => {
        const active = value === status.type;
        const none = status.sets === 0 && status.standalone === 0;
        return (
          <button
            key={status.type}
            type="button"
            aria-pressed={active}
            aria-label={statusTitle(status)}
            title={statusTitle(status)}
            disabled={none && !active}
            onClick={() => onChange(active ? "" : status.type)}
            className={cn(
              chipClass(active),
              !active && "bg-background/60",
              none && !active && "cursor-default opacity-50 active:scale-100"
            )}
          >
            {status.saved && <Check className="h-3.5 w-3.5 text-green-400" strokeWidth={3} />}
            {!status.saved && anySaved && !none && <Minus className="h-3.5 w-3.5 text-amber-400" strokeWidth={3} />}
            {status.label}
            {status.sets > 0 && <span className="tabular-nums opacity-70">{status.sets}</span>}
          </button>
        );
      })}
    </div>
  );
}
