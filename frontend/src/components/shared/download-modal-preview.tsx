import { formatImageTypeLabel } from "@/helper/format-image-type";
import { Clock } from "lucide-react";

import { Fragment } from "react";

import { AssetImage } from "@/components/shared/asset-image";

import { cn } from "@/lib/cn";
import type { AspectRatio } from "@/lib/image-sizes";

import type { CollectionItemImageFile, ImageFile } from "@/types/media-and-posters/sets";
import { DOWNLOAD_IMAGE_TYPE_OPTIONS } from "@/types/ui-options";

// An item's images in the download window, and which of them download
export interface PreviewItem {
  key: string;
  title: string;
  images: ImageFile[]; // The set's images the item can download now
  selected: string[]; // The types that download
  waiting: string[]; // The selected types the set has no image of yet
  toggle?: (type: string) => void; // Picks or unpicks a type, none when the item's types can't change
}

// The most titlecards shown for an item, the rest are counted
const MAX_TITLECARDS = 60;

// The preview's sections, each a grid in its own order: the collection's image first, then each item's
// single is the title for one image, cols is for the narrow pane, roomyCols for the wide one.
// main sections with one image each share one grid.
const SECTIONS = [
  {
    title: "Posters",
    single: "Poster",
    types: ["collection_poster", "poster"],
    cols: "grid-cols-3",
    roomyCols: "grid-cols-5",
    main: true,
  },
  {
    title: "Backdrops",
    single: "Backdrop",
    types: ["collection_backdrop", "backdrop"],
    cols: "grid-cols-2",
    roomyCols: "grid-cols-3",
    main: true,
  },
  {
    title: "Square art",
    single: "Square art",
    types: ["collection_square_art", "square_art"],
    cols: "grid-cols-3",
    roomyCols: "grid-cols-5",
    main: true,
  },
  { title: "Thumbs", single: "Thumb", types: ["thumb"], cols: "grid-cols-2", roomyCols: "grid-cols-3", main: true },
  {
    title: "Logos",
    single: "Logo",
    types: ["collection_logo", "logo"],
    cols: "grid-cols-2",
    roomyCols: "grid-cols-3",
    main: true,
  },
  {
    title: "Season posters",
    single: "Season poster",
    types: ["season_poster"],
    cols: "grid-cols-3",
    roomyCols: "grid-cols-5",
    main: false,
  },
  {
    title: "Season backdrops",
    single: "Season backdrop",
    types: ["season_backdrop"],
    cols: "grid-cols-2",
    roomyCols: "grid-cols-3",
    main: false,
  },
  {
    title: "Titlecards",
    single: "Titlecard",
    types: ["titlecard"],
    cols: "grid-cols-3",
    roomyCols: "grid-cols-3",
    main: false,
  },
];

const imageAspect = (type: string): AspectRatio => {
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

// An image in the preview, with the item it's for
interface Tile {
  key: string;
  image: ImageFile;
  on: boolean;
  itemTitle: string;
  itemOrder: number; // -1 for the collection's own images
  toggle?: () => void; // Picks or unpicks the image's type
}

const pad = (n?: number) => String(n ?? 0).padStart(2, "0");

// The tile's caption, like Season 01, S01E03 · Pilot, or the item's title when there are several
const tileLabel = (tile: Tile, manyItems: boolean) => {
  const { image } = tile;
  const item = manyItems && tile.itemOrder >= 0 ? tile.itemTitle : "";
  switch (image.type) {
    case "season_poster":
    case "season_backdrop":
      return [item, image.season_number === 0 ? "Specials" : `Season ${pad(image.season_number)}`]
        .filter(Boolean)
        .join(" · ");
    case "titlecard":
      return [item, `E${pad(image.episode_number)}`, image.title].filter(Boolean).join(" · ");
    default:
      if (tile.itemOrder < 0) return "Collection";
      return item || formatImageTypeLabel({ image_type: image.type });
  }
};

// Specials come after the other seasons
const seasonOrder = (season?: number) => (season === undefined ? -1 : season === 0 ? 10_000 : season);

// groupBySeason splits titlecards into their item's seasons, like Season 01 or Specials
function groupBySeason(tiles: Tile[], split: boolean) {
  if (!split) return [{ key: "all", title: "", tiles }];
  const groups: { key: string; title: string; tiles: Tile[] }[] = [];
  for (const tile of tiles) {
    const key = `${tile.itemOrder}-${tile.image.season_number}`;
    let group = groups.find((g) => g.key === key);
    if (!group) {
      const season = tile.image.season_number === 0 ? "Specials" : `Season ${pad(tile.image.season_number)}`;
      group = { key, title: season, tiles: [] };
      groups.push(group);
    }
    group.tiles.push(tile);
  }
  return groups;
}

function PreviewTile({ tile, label }: { tile: Tile; label: string }) {
  const content = (
    <>
      <AssetImage
        image={tile.image}
        imageType="mediux"
        aspect={imageAspect(tile.image.type)}
        className="w-full"
        captions={false}
      />
      <span className="mt-0.5 block truncate text-[11px] text-muted-foreground" title={label}>
        {label}
      </span>
    </>
  );
  const className = cn("min-w-0 transition-opacity", !tile.on && "opacity-25 grayscale");
  if (!tile.toggle) return <div className={className}>{content}</div>;

  // A click picks or unpicks the image's type, like its chip in the options
  const typeLabel = formatImageTypeLabel({ image_type: tile.image.type });
  return (
    <button
      type="button"
      aria-pressed={tile.on}
      aria-label={`${tile.on ? "Don't download" : "Download"} ${tile.itemTitle} ${typeLabel}`}
      title={tile.on ? "Click to not download this type" : "Click to download this type"}
      className={cn(
        className,
        "cursor-pointer rounded-md text-left outline-none hover:opacity-80 focus-visible:ring-2 focus-visible:ring-[var(--primary-dynamic)]",
        !tile.on && "hover:opacity-60"
      )}
      onClick={tile.toggle}
    >
      {content}
    </button>
  );
}

// DownloadPreview shows the set's images beside the download window's options, faded when they don't download
export function DownloadPreview({
  items,
  collection,
  roomy = false,
}: {
  items: PreviewItem[];
  collection?: {
    title: string;
    images: CollectionItemImageFile[];
    selected: string[];
    toggle?: (type: string) => void;
  };
  roomy?: boolean; // The preview has the window's wide pane, so more images fit in a row
}) {
  const manyItems = items.length > 1;
  // Every image, with whether it downloads
  const tiles: Tile[] = [
    ...(collection?.images ?? []).map((image) => ({
      key: `collection-${image.id}`,
      image: image as unknown as ImageFile,
      on: collection?.selected.includes(image.type) ?? false,
      itemTitle: collection?.title ?? "",
      itemOrder: -1,
      toggle: collection?.toggle ? () => collection.toggle?.(image.type) : undefined,
    })),
    ...items.flatMap((item, itemOrder) =>
      item.images.map((image) => ({
        key: `${item.key}-${image.id}`,
        image,
        on: item.selected.includes(image.type),
        itemTitle: item.title,
        itemOrder,
        toggle: item.toggle ? () => item.toggle?.(image.type) : undefined,
      }))
    ),
  ];
  // Each section's images, in order, leaving out the empty ones
  const sections = SECTIONS.map((section) => ({
    section,
    inSection: tiles
      .filter((tile) => section.types.includes(tile.image.type))
      .sort(
        (a, b) =>
          section.types.indexOf(a.image.type) - section.types.indexOf(b.image.type) ||
          a.itemOrder - b.itemOrder ||
          seasonOrder(a.image.season_number) - seasonOrder(b.image.season_number) ||
          (a.image.episode_number ?? 0) - (b.image.episode_number ?? 0)
      ),
  })).filter(({ inSection }) => inSection.length > 0);
  // When there's one of each main image, they share a grid to save space
  const mainSections = sections.filter(({ section }) => section.main);
  const combineMain = mainSections.length > 1 && mainSections.every(({ inSection }) => inSection.length === 1);

  // The waiting types, with the items that wait on them
  const waiting = new Map<string, number>();
  for (const item of items) {
    for (const type of item.waiting) waiting.set(type, (waiting.get(type) ?? 0) + 1);
  }

  return (
    <div className="flex flex-col gap-4">
      <span className="text-xs font-medium tracking-wider text-muted-foreground uppercase">What will download</span>

      {/* The types this set has no image of yet */}
      {waiting.size > 0 && (
        <p className="flex items-start gap-1.5 text-xs text-sky-300">
          <Clock className="mt-px h-3.5 w-3.5 shrink-0" />
          <span>
            Waiting for{" "}
            {[...waiting.entries()]
              .map(([type, count]) => {
                const label = DOWNLOAD_IMAGE_TYPE_OPTIONS.find((opt) => opt.value === type)?.label ?? type;
                return manyItems && count < items.length ? `${label} (${count})` : label;
              })
              .join(", ")}
            , which this set doesn&apos;t have yet
          </span>
        </p>
      )}

      {/* One poster, backdrop, square art, thumb and logo share a grid */}
      {combineMain && (
        <div className="grid grid-cols-3 items-start gap-2">
          {sections
            .filter(({ section }) => section.main)
            .map(({ inSection }) => (
              <PreviewTile key={inSection[0].key} tile={inSection[0]} label={tileLabel(inSection[0], manyItems)} />
            ))}
        </div>
      )}

      {sections
        .filter(({ section }) => !combineMain || !section.main)
        .map(({ section, inSection }) => {
          // Only the first titlecards of each item show
          const shownPerItem = new Map<number, number>();
          const shown = inSection.filter((tile) => {
            if (tile.image.type !== "titlecard") return true;
            const count = (shownPerItem.get(tile.itemOrder) ?? 0) + 1;
            shownPerItem.set(tile.itemOrder, count);
            return count <= MAX_TITLECARDS;
          });
          const hidden = inSection.length - shown.length;
          const on = inSection.filter((tile) => tile.on).length;
          return (
            <section key={section.title} className="flex flex-col gap-1.5">
              <span className="flex items-baseline gap-1.5 text-xs font-medium text-foreground/80">
                {inSection.length === 1 ? section.single : section.title}
                {/* One image shows no count */}
                {inSection.length > 1 && (
                  <span className="text-muted-foreground tabular-nums">
                    {on === inSection.length ? inSection.length : `${on} of ${inSection.length}`}
                  </span>
                )}
              </span>
              {/* Titlecards are split by season */}
              {groupBySeason(shown, section.title === "Titlecards").map((group) => (
                <Fragment key={group.key}>
                  {group.title && <span className="mt-1 text-[11px] text-muted-foreground">{group.title}</span>}
                  <div className={cn("grid gap-2", roomy ? section.roomyCols : section.cols)}>
                    {group.tiles.map((tile) => (
                      <PreviewTile key={tile.key} tile={tile} label={tileLabel(tile, manyItems)} />
                    ))}
                  </div>
                </Fragment>
              ))}
              <div className={cn("grid gap-2 empty:hidden", roomy ? section.roomyCols : section.cols)}>
                {hidden > 0 && (
                  <div
                    className={cn(
                      "flex aspect-video items-center justify-center rounded-md border border-dashed border-border text-center text-xs text-muted-foreground",
                      !shown[shown.length - 1]?.on && "opacity-25"
                    )}
                  >
                    +{hidden} more
                  </div>
                )}
              </div>
            </section>
          );
        })}
    </div>
  );
}
