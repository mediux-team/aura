import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";
import type { ImageFile } from "@/types/media-and-posters/sets";
import type { TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS } from "@/types/ui-options";

// When seasons are loaded, season images and titlecards need a matching season or episode.
// Specials are season 0. A collection set can have images for several movies.
export const isImageAvailable = (image: ImageFile, type: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS, item: MediaItem) => {
  if (image.type !== type) return false;
  if (image.item_tmdb_id?.trim() && image.item_tmdb_id !== item.tmdb_id) return false;

  const seasons = item.series?.seasons;
  if (!seasons) return true;
  switch (type) {
    case "season_poster":
    case "season_backdrop":
      return seasons.some((season) => season.season_number === image.season_number);
    case "titlecard":
      return seasons.some(
        (season) =>
          season.season_number === image.season_number &&
          season.episodes.some((episode) => episode.episode_number === image.episode_number)
      );
    default:
      return true;
  }
};

export const availableImageCount = (images: ImageFile[], type: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS, item: MediaItem) =>
  images.filter((image) => isImageAvailable(image, type, item)).length;
