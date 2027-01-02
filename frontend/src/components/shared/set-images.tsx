import { useMemo, useState } from "react";

import { AssetImage, SingleItemSet, isSingleItemSet } from "@/components/shared/asset-image";
import { getReleaseEpoch, hasEpisode, hasSeason, isInServer } from "@/components/shared/carousel-display";
import { ChoiceChips } from "@/components/shared/filter-panel";
import { formatNumber } from "@/components/statistics/format";

import { cn } from "@/lib/cn";
import type { AspectRatio } from "@/lib/image-sizes";

import type { ImageFile, IncludedItem, SetRef } from "@/types/media-and-posters/sets";

type IncludedItems = { [tmdb_id: string]: IncludedItem };

// Each image type's name, in the order they're listed
const TYPE_NAMES: [type: string, one: string, many: string][] = [
  ["collection_poster", "Collection Poster", "Collection Posters"],
  ["collection_backdrop", "Collection Backdrop", "Collection Backdrops"],
  ["collection_square_art", "Collection Square Art", "Collection Square Art"],
  ["collection_logo", "Collection Logo", "Collection Logos"],
  ["poster", "Poster", "Posters"],
  ["backdrop", "Backdrop", "Backdrops"],
  ["square_art", "Square Art", "Square Art"],
  ["logo", "Logo", "Logos"],
  ["thumb", "Thumb", "Thumbs"],
  ["season_poster", "Season Poster", "Season Posters"],
  ["season_backdrop", "Season Backdrop", "Season Backdrops"],
  ["titlecard", "Titlecard", "Titlecards"],
];

// setImageCounts is how many images of each type the sets have, like "10 Season Posters"
// A show's season images, which start their own line of counts on a phone
export const SEASON_IMAGE_TYPES = ["season_poster", "season_backdrop", "titlecard"];

export function setImageCounts(sets: SetRef[]): { type: string; label: string }[] {
  const images = sets.flatMap((set) => set.images ?? []);
  // A set for one item has one of most types, so those leave out the 1
  const single = isSingleItemSet(images);
  return TYPE_NAMES.flatMap(([type, one, many]) => {
    const count = images.filter((image) => image.type === type).length;
    if (count === 0) return [];
    const label = count === 1 ? (single ? one : `1 ${one}`) : `${formatNumber(count)} ${many}`;
    return [{ type, label }];
  });
}

// The aspect each image type is shown in
const ASPECTS: Record<string, AspectRatio> = {
  poster: "poster",
  backdrop: "backdrop",
  square_art: "square",
  logo: "logo",
  thumb: "thumb",
};

// On bigger screens, widths that give every aspect the same height
const WIDTHS: Record<string, string> = {
  poster: "sm:w-30 lg:w-40",
  square: "sm:w-45 lg:w-60",
  backdrop: "sm:w-80 lg:w-[26.67rem]",
  thumb: "sm:w-80 lg:w-[26.67rem]",
  logo: "sm:w-80 lg:w-[26.67rem]",
};

// On a phone, without a poster beside a wide image, each image's width
const PHONE_WIDTHS: Record<string, string> = {
  poster: "max-sm:w-24",
  square: "max-sm:w-40",
  backdrop: "max-sm:w-full",
  thumb: "max-sm:w-full",
  logo: "max-sm:w-full",
};

// The rows of the phone grid
const PHONE_ROWS = [
  "max-sm:row-start-1",
  "max-sm:row-start-2",
  "max-sm:row-start-3",
  "max-sm:row-start-4",
  "max-sm:row-start-5",
];

// phoneCells is where each image goes on a phone. The columns are 3:8, so a 2:3 poster lines up with a 16:9
// image, and a square with an 8:3 logo. Each poster and square art gets a wide image beside it from the ones
// the title has, and the wide images left over take a whole row.
function phoneCells(images: ImageFile[]) {
  const of = (type: string) => images.find((image) => baseType(image) === type);
  const wide = ["backdrop", "logo", "thumb"].map(of).filter((image): image is ImageFile => !!image);
  const take = (types: string[]) => {
    const found = types.map(of).find((image) => image && wide.includes(image));
    if (found) wide.splice(wide.indexOf(found), 1);
    return found;
  };
  const poster = of("poster");
  const square = of("square_art");
  // The square art takes the logo first, as they line up
  let squarePartner = square ? take(["logo"]) : undefined;
  const posterPartner = poster ? take(["backdrop", "thumb", "logo"]) : undefined;
  if (square && !squarePartner) squarePartner = take(["thumb", "backdrop"]);

  const cells = new Map<string, string>();
  let row = 0;
  for (const [narrow, partner] of [
    [poster, posterPartner],
    [square, squarePartner],
  ]) {
    if (!narrow) continue;
    cells.set(narrow.id, `max-sm:col-start-1 ${PHONE_ROWS[row]}`);
    if (partner) cells.set(partner.id, `max-sm:col-start-2 ${PHONE_ROWS[row]}`);
    row++;
  }
  for (const image of wide) {
    cells.set(image.id, `max-sm:col-span-2 ${PHONE_ROWS[row]}`);
    row++;
  }
  return cells;
}

// The newest image first
const newestFirst = (a: ImageFile, b: ImageFile) =>
  new Date(b.modified ?? 0).getTime() - new Date(a.modified ?? 0).getTime();

// The newest image of a type
const newest = (images: ImageFile[], type: string) =>
  images.filter((image) => image.type === type).sort(newestFirst)[0];

// The name of a season
const seasonName = (season: number) => (season === 0 ? "Specials" : `Season ${season}`);

// Seasons in order, the Specials last
const bySeason = (a: number, b: number) => (a === 0 ? 1 : b === 0 ? -1 : a - b);

// The title of an item in the set, with its year
function itemTitle(includedItems: IncludedItems, tmdbID: string) {
  const info = includedItems[tmdbID]?.mediux_info;
  const item = includedItems[tmdbID]?.media_item;
  const title = item?.title || info?.title || "Unknown";
  const released = getReleaseEpoch(includedItems, tmdbID);
  const year = item?.year || (released ? new Date(released).getFullYear() : 0);
  return year ? `${title} (${year})` : title;
}

// A heading over a row of images, saying when the item isn't in your library
function RowHeading({ title, missing }: { title: string; missing?: boolean }) {
  return (
    <h3 className="mb-2 flex w-0 min-w-full flex-wrap items-baseline gap-x-2 text-sm font-semibold">
      {title}
      {missing && <span className="text-xs font-normal text-muted-foreground">Not in your library</span>}
    </h3>
  );
}

// The type an image is shown as, a collection's images like a title's
const baseType = (image: ImageFile) => image.type.replace(/^collection_/, "");

// phoneGrid is whether a phone shows the images in two columns, a poster or square art beside a wide image
const phoneGrid = (images: ImageFile[]) =>
  images.some((image) => ["poster", "square_art"].includes(baseType(image))) &&
  images.some((image) => ["backdrop", "logo", "thumb"].includes(baseType(image)));

// A title's images with its name, as wide as its images so titles with few images sit side by side
function TitleBlock({
  heading,
  images,
  children,
}: {
  heading?: React.ReactNode;
  images: ImageFile[];
  children: React.ReactNode;
}) {
  return (
    <div className={cn("w-fit max-w-full", phoneGrid(images) && "max-sm:w-full")}>
      {heading}
      {children}
    </div>
  );
}

// TitleImageRow is a title's images at the same height. On bigger screens they wrap onto as many rows as the
// width needs, and on a phone they're in two columns.
function TitleImageRow({
  images,
  includedItems,
  matched,
  dim,
}: {
  images: ImageFile[];
  includedItems: IncludedItems;
  matched: boolean;
  dim: boolean;
}) {
  const grid = phoneGrid(images);
  const cells = phoneCells(images);
  return (
    <div
      className={cn(
        "items-start gap-2 sm:flex sm:flex-wrap sm:gap-3",
        grid ? "grid grid-cols-[3fr_8fr]" : "flex flex-wrap"
      )}
    >
      {images.map((image) => {
        const aspect = ASPECTS[baseType(image)] ?? "poster";
        return (
          <div
            key={image.id}
            className={cn(
              "min-w-0 shrink-0",
              WIDTHS[aspect],
              grid ? cells.get(image.id) : PHONE_WIDTHS[aspect],
              dim && "opacity-35"
            )}
          >
            <AssetImage
              image={image}
              imageType="mediux"
              aspect={aspect}
              className="w-full"
              frameClassName={aspect === "logo" ? "max-sm:aspect-[8/3]" : undefined}
              includedItems={includedItems}
              matchedToItem={matched}
            />
          </div>
        );
      })}
    </div>
  );
}

// hasSeasonImages is whether a set has season images or titlecards, which take the full width
export const hasSeasonImages = (set: SetRef) =>
  (set.images ?? []).some((image) => ["season_poster", "season_backdrop", "titlecard"].includes(image.type));

// SetImages is a set's images: the collection's own, each title's, its seasons and its titlecards
export function SetImages({
  set,
  includedItems = {},
  dimNotFound = false,
  compact = false,
}: {
  set: SetRef;
  includedItems?: IncludedItems;
  dimNotFound?: boolean; // Items not in your library are dimmed and listed last
  compact?: boolean; // Under the set's own header, like in a box set, without the Images heading
}) {
  const images = useMemo(() => set.images ?? [], [set.images]);
  const inLibrary = (tmdbID: string) => {
    const found = isInServer(includedItems, tmdbID);
    return Boolean(found && typeof found !== "boolean");
  };

  // The collection's own images
  const collectionImages = ["collection_poster", "collection_backdrop", "collection_square_art", "collection_logo"]
    .map((type) => newest(images, type))
    .filter(Boolean);

  // Each title's images, the ones in your library first, then by release
  const titleTypes = ["poster", "backdrop", "square_art", "logo", "thumb"];
  const titleIDs = [
    ...new Set(images.filter((image) => titleTypes.includes(image.type)).map((image) => image.item_tmdb_id)),
  ]
    .filter(Boolean)
    .sort((a, b) => {
      if (dimNotFound && inLibrary(a) !== inLibrary(b)) return inLibrary(a) ? -1 : 1;
      return getReleaseEpoch(includedItems, a) - getReleaseEpoch(includedItems, b) || a.localeCompare(b);
    });
  // Each title is named when the set has more than one, or the collection's images too
  const nameTitles = titleIDs.length > 1 || collectionImages.length > 0;

  // The shows with season images or titlecards
  const showIDs = [
    ...new Set(
      images
        .filter((image) => ["season_poster", "season_backdrop", "titlecard"].includes(image.type))
        .map((image) => image.item_tmdb_id)
    ),
  ].filter(Boolean);

  const hasImages = collectionImages.length > 0 || titleIDs.length > 0 || showIDs.length > 0;
  if (!hasImages) {
    return <p className="text-sm text-muted-foreground">This set has no images.</p>;
  }

  return (
    <SingleItemSet images={images}>
      <div className="flex flex-col gap-8">
        {(collectionImages.length > 0 || titleIDs.length > 0) && (
          <section className="flex flex-col gap-5">
            {!compact && <h2 className="text-lg font-semibold">{titleIDs.length > 1 ? "Movies" : "Images"}</h2>}
            {/* Titles with few images sit side by side */}
            <div className="flex flex-wrap items-start gap-x-6 gap-y-6 max-sm:gap-x-3">
              {collectionImages.length > 0 && (
                <TitleBlock heading={<RowHeading title="Collection" />} images={collectionImages}>
                  <TitleImageRow images={collectionImages} includedItems={includedItems} matched={true} dim={false} />
                </TitleBlock>
              )}
              {titleIDs.map((tmdbID) => {
                const matched = inLibrary(tmdbID);
                const forTitle = images.filter((image) => image.item_tmdb_id === tmdbID);
                const shown = titleTypes.map((type) => newest(forTitle, type)).filter(Boolean);
                return (
                  <TitleBlock
                    key={tmdbID}
                    heading={
                      nameTitles && (
                        <RowHeading title={itemTitle(includedItems, tmdbID)} missing={dimNotFound && !matched} />
                      )
                    }
                    images={shown}
                  >
                    <TitleImageRow
                      images={shown}
                      includedItems={includedItems}
                      matched={matched}
                      dim={dimNotFound && !matched}
                    />
                  </TitleBlock>
                );
              })}
            </div>
          </section>
        )}

        {showIDs.map((tmdbID) => (
          <ShowSeasonImages
            key={tmdbID}
            tmdbID={tmdbID}
            images={images.filter((image) => image.item_tmdb_id === tmdbID)}
            includedItems={includedItems}
            dimNotFound={dimNotFound}
            showName={showIDs.length > 1 ? itemTitle(includedItems, tmdbID) : ""}
          />
        ))}
      </div>
    </SingleItemSet>
  );
}

// ShowSeasonImages is a show's season posters and backdrops, and its titlecards one season at a time
function ShowSeasonImages({
  tmdbID,
  images,
  includedItems,
  dimNotFound,
  showName,
}: {
  tmdbID: string;
  images: ImageFile[];
  includedItems: IncludedItems;
  dimNotFound: boolean;
  showName: string; // Shown in the headings when the set has more than one show
}) {
  const seasonImages = images.filter((image) => image.type === "season_poster" || image.type === "season_backdrop");
  const seasons = [...new Set(seasonImages.map((image) => image.season_number ?? 0))].sort(bySeason);
  const withBackdrops = seasonImages.some((image) => image.type === "season_backdrop");

  const titlecards = images.filter((image) => image.type === "titlecard");
  const cardSeasons = [...new Set(titlecards.map((image) => image.season_number ?? 0))].sort(bySeason);
  // The first season in your library is picked first
  const firstSeason =
    cardSeasons.find((season) => !dimNotFound || hasSeason(includedItems, tmdbID, season)) ?? cardSeasons[0];
  const [pickedSeason, setPickedSeason] = useState<number | undefined>(undefined);
  const shownSeason = pickedSeason !== undefined && cardSeasons.includes(pickedSeason) ? pickedSeason : firstSeason;
  const shownCards = titlecards
    .filter((image) => (image.season_number ?? 0) === shownSeason)
    .sort((a, b) => (a.episode_number ?? 0) - (b.episode_number ?? 0) || newestFirst(a, b));

  const episodeTitle = (season: number, episode?: number) => {
    const item = includedItems[tmdbID]?.media_item;
    return item?.series?.seasons
      ?.find((s) => s.season_number === season)
      ?.episodes?.find((e) => e.episode_number === episode)?.title;
  };
  const named = (heading: string) => (showName ? `${showName} · ${heading}` : heading);

  return (
    <>
      {seasons.length > 0 && (
        <section className="flex flex-col gap-3">
          <h2 className="text-lg font-semibold">
            {named(withBackdrops ? "Season Posters & Backdrops" : "Season Posters")}
          </h2>
          <div
            className={cn(
              "grid gap-x-3 gap-y-4",
              withBackdrops
                ? "grid-cols-1 sm:grid-cols-2 xl:grid-cols-3"
                : "grid-cols-3 sm:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6"
            )}
          >
            {seasons.map((season) => {
              const matched = hasSeason(includedItems, tmdbID, season);
              const forSeason = seasonImages.filter((image) => (image.season_number ?? 0) === season);
              const poster = newest(forSeason, "season_poster");
              const backdrop = newest(forSeason, "season_backdrop");
              return (
                <div
                  key={season}
                  className={cn("flex min-w-0 flex-col gap-1.5", dimNotFound && !matched && "opacity-35")}
                >
                  <span className="text-xs font-medium text-muted-foreground">{seasonName(season)}</span>
                  <div className={cn("grid items-start gap-2", withBackdrops && "grid-cols-[3fr_8fr]")}>
                    {[poster, backdrop].map(
                      (image, index) =>
                        image && (
                          <div
                            key={image.id}
                            className={cn("min-w-0", withBackdrops && (index === 0 ? "col-start-1" : "col-start-2"))}
                          >
                            <AssetImage
                              image={image}
                              imageType="mediux"
                              aspect={image.type === "season_poster" ? "poster" : "backdrop"}
                              className="w-full"
                              includedItems={includedItems}
                              matchedToItem={matched}
                            />
                          </div>
                        )
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      )}

      {cardSeasons.length > 0 && shownSeason !== undefined && (
        <section className="flex flex-col gap-3">
          <h2 className="text-lg font-semibold">{named("Titlecards")}</h2>
          {/* One season at a time */}
          <ChoiceChips
            options={cardSeasons.map((season) => ({
              value: String(season),
              label: seasonName(season),
              count: titlecards.filter((image) => (image.season_number ?? 0) === season).length,
            }))}
            value={String(shownSeason)}
            onChange={(value) => setPickedSeason(Number(value))}
          />
          <div className="grid grid-cols-2 gap-x-3 gap-y-4 md:grid-cols-3 xl:grid-cols-4">
            {shownCards.map((card) => {
              const matched = hasEpisode(includedItems, tmdbID, shownSeason, card.episode_number);
              const title = episodeTitle(shownSeason, card.episode_number);
              return (
                <div
                  key={card.id}
                  className={cn("flex min-w-0 flex-col gap-1.5", dimNotFound && !matched && "opacity-35")}
                >
                  <AssetImage
                    image={card}
                    imageType="mediux"
                    aspect="titlecard"
                    className="w-full"
                    includedItems={includedItems}
                    matchedToItem={matched}
                  />
                  <span className="truncate text-xs text-muted-foreground" title={title}>
                    <span className="font-medium text-foreground/80">Episode {card.episode_number ?? "?"}</span>
                    {title && ` · ${title}`}
                  </span>
                </div>
              );
            })}
          </div>
        </section>
      )}
    </>
  );
}
