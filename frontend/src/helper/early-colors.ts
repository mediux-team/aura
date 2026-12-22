import { type ImageColors, pickImageColors } from "@/helper/image-colors";

import { resizedImage } from "@/lib/image-sizes";
import { posterKey } from "@/lib/poster-key";

// The colours of an item's or collection's page, picked before you open it so they fade in as it opens

type PageType = "item" | "collection";

const DEFAULT_WIDTH = 384;

interface EarlyColors {
  width: number; // The image size they're from, as another size can give a slightly different colour
  colors?: ImageColors | null; // Null when the images have no colour, not set while they're loading
  picked: Promise<ImageColors | null>;
}
const early = new Map<string, EarlyColors>();

export const earlyColors = (key: string | undefined) => (key ? early.get(key) : undefined);

// rememberColors keeps what the page found, as its images may have changed
export const rememberColors = (key: string, colors: ImageColors | null) =>
  early.set(key, { width: early.get(key)?.width ?? DEFAULT_WIDTH, colors, picked: Promise.resolve(colors) });

// themeImageURLs lists the images a page takes its colours from, the same size as the ones picked early
export function themeImageURLs(type: PageType, ratingKey: string | undefined, imageVersion?: number): string[] {
  if (!ratingKey) return [];
  const width = earlyColors(posterKey(type, ratingKey))?.width ?? DEFAULT_WIDTH;
  const version = imageVersion ? `&cb=${imageVersion}` : "";
  return ["poster", "backdrop"].map((image) =>
    resizedImage(`/api/images/media/${type}?rating_key=${ratingKey}&image_type=${image}${version}`, width)
  );
}

// pickEarly picks the page's colours. The poster on a card has loaded already, so it's used as it is.
export function pickEarly(type: PageType, ratingKey: string | undefined, card?: HTMLImageElement | null) {
  const key = posterKey(type, ratingKey);
  if (!key || early.has(key)) return;
  const poster = card?.complete && card.naturalWidth ? card : undefined;
  const width = poster && Number(new URL(poster.currentSrc).searchParams.get("w"));

  const entry: EarlyColors = { width: width || DEFAULT_WIDTH, picked: Promise.resolve(null) };
  early.set(key, entry);
  entry.picked = pickImageColors(themeImageURLs(type, ratingKey), {
    poster,
    onPicked: (colors) => (entry.colors = colors),
  });
}
