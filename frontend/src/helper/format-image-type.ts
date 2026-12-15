export interface ImageTypeLabelInput {
  image_type: string;
  season_number?: number | null;
  episode_number?: number | null;
}

// Formats an image's type/season/episode into a short human-readable label,
// e.g. "Poster", "Backdrop", "Season 01 Poster", "S01E03 Titlecard".
export const formatImageTypeLabel = (image: ImageTypeLabelInput): string => {
  const season =
    image.season_number !== undefined && image.season_number !== null
      ? String(image.season_number).padStart(2, "0")
      : undefined;
  const episode =
    image.episode_number !== undefined && image.episode_number !== null
      ? String(image.episode_number).padStart(2, "0")
      : undefined;

  switch (image.image_type) {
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
      return image.season_number === 0 ? "Specials Poster" : `Season ${season ?? "??"} Poster`;
    case "season_backdrop":
      return image.season_number === 0 ? "Specials Backdrop" : `Season ${season ?? "??"} Backdrop`;
    case "titlecard":
      return `S${season ?? "??"}E${episode ?? "??"} Titlecard`;
    case "collection_poster":
      return "Collection Poster";
    case "collection_backdrop":
      return "Collection Backdrop";
    case "collection_logo":
      return "Collection Logo";
    case "collection_square_art":
      return "Collection Square Art";
    default:
      return "";
  }
};

const pad = (n: number) => String(n).padStart(2, "0");

// runs splits sorted numbers into runs that follow on, like 1-3, 5, 7-9
const runs = (numbers: number[]) => {
  const result: [number, number][] = [];
  for (const n of [...new Set(numbers)].sort((a, b) => a - b)) {
    const last = result[result.length - 1];
    if (last && n === last[1] + 1) last[1] = n;
    else result.push([n, n]);
  }
  return result;
};

// formatImageTypeLabels labels the images with runs of seasons and episodes shortened,
// e.g. "Poster", "Season 01–03 Posters", "S01 E01–E09 Titlecards"
export const formatImageTypeLabels = (images: ImageTypeLabelInput[]): string[] => {
  const labels: string[] = [];
  const seasonPosters: number[] = [];
  const titlecards = new Map<number, number[]>(); // Episodes by season

  for (const image of images) {
    if (image.image_type === "season_poster" && image.season_number != null && image.season_number > 0) {
      seasonPosters.push(image.season_number);
    } else if (image.image_type === "titlecard" && image.season_number != null && image.episode_number != null) {
      titlecards.set(image.season_number, [...(titlecards.get(image.season_number) ?? []), image.episode_number]);
    } else {
      const label = formatImageTypeLabel(image);
      if (label && !labels.includes(label)) labels.push(label);
    }
  }

  for (const [first, last] of runs(seasonPosters)) {
    labels.push(first === last ? `Season ${pad(first)} Poster` : `Season ${pad(first)}–${pad(last)} Posters`);
  }
  for (const season of [...titlecards.keys()].sort((a, b) => a - b)) {
    for (const [first, last] of runs(titlecards.get(season)!)) {
      labels.push(
        first === last
          ? `S${pad(season)} E${pad(first)} Titlecard`
          : `S${pad(season)} E${pad(first)}–E${pad(last)} Titlecards`
      );
    }
  }
  return labels;
};

// collectionImageName is a collection image's type without "collection", like "square art"
export const collectionImageName = (type: string) => type.replace(/^collection_/, "").replaceAll("_", " ");

// joinNames lists names like "poster, logo and square art"
export const joinNames = (names: string[]) =>
  names.length <= 1 ? (names[0] ?? "") : `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`;

// pluralImageType is an image type's label for more than one, square art stays as it is
export const pluralImageType = (label: string) => (label.endsWith("Art") ? label : `${label}s`);
