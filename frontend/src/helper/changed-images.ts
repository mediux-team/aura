import { formatImageTypeLabels, joinNames } from "@/helper/format-image-type";

import type { DBSavedItem } from "@/types/database/db-poster-set";
import type { ChangedImage } from "@/types/media-and-posters/changed-image";
import type { ImageFile } from "@/types/media-and-posters/sets";
import { type SavedAsset, imageSpot } from "@/types/media-and-posters/standalone";

// A changed image with the image saved in aura for its spot
export interface ChangedImageCompare {
  changed: ChangedImage;
  saved?: ImageFile;
  creator: string;
}

// changedImagesText says what changed where, like "Changed on Plex and Emby: Poster, Season 02 Poster"
export const changedImagesText = (changed: ChangedImage[]) => {
  const byServer = new Map<string, { name: string; images: ChangedImage[] }>();
  for (const image of changed) {
    const server = byServer.get(image.server_id) ?? { name: image.server_name, images: [] };
    server.images.push(image);
    byServer.set(image.server_id, server);
  }
  // Media servers with the same changed images share a line
  const byLabels = new Map<string, string[]>();
  for (const { name, images } of byServer.values()) {
    const labels = formatImageTypeLabels(images.map((image) => ({ ...image, image_type: image.type }))).join(", ");
    byLabels.set(labels, [...(byLabels.get(labels) ?? []), name]);
  }
  return [...byLabels].map(([labels, servers]) => `Changed on ${joinNames(servers)}: ${labels}`).join(". ");
};

// changedSetImages is each changed image with the saved set's image for it, from the set downloaded last
export const changedSetImages = (item: DBSavedItem): ChangedImageCompare[] => {
  const sets = [...item.poster_sets].sort((a, b) => Date.parse(b.last_downloaded) - Date.parse(a.last_downloaded));
  return (item.changed_images ?? []).map((changed) => {
    for (const set of sets) {
      const image = set.images?.find((image) => imageSpot(image) === imageSpot(changed));
      if (image && set.selected_types[changed.type as keyof typeof set.selected_types]) {
        return { changed, saved: image, creator: set.creator };
      }
    }
    return { changed, creator: "" };
  });
};

// changedAssetImages is each changed image with the standalone image saved for it
export const changedAssetImages = (assets: SavedAsset[]): ChangedImageCompare[] =>
  assets.flatMap((asset) =>
    (asset.changed_images ?? []).map((changed) => ({ changed, saved: asset, creator: asset.creator }))
  );

// changedImageURL is the image the media server shows now
export const changedImageURL = (
  item: { tmdb_id: string; library_title: string; edition?: string },
  changed: ChangedImage,
  cacheBust: number
) => {
  const params = new URLSearchParams({
    server_id: changed.server_id,
    tmdb_id: item.tmdb_id,
    library_title: item.library_title,
    edition: item.edition ?? "",
    image_type: changed.type,
    cb: String(cacheBust),
  });
  if (changed.season_number != null) params.set("season_number", String(changed.season_number));
  if (changed.episode_number != null) params.set("episode_number", String(changed.episode_number));
  return `/api/images/media/current?${params.toString()}`;
};
