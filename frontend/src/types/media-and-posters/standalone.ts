import type { ChangedImage } from "@/types/media-and-posters/changed-image";
import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";
import type { ImageFile } from "@/types/media-and-posters/sets";

// A MediUX image that isn't in a set, for one spot of a title
export interface StandaloneAsset extends ImageFile {
  creator: string;
  created: string; // When the creator uploaded it
}

// A standalone image saved for one spot of an item, set downloads don't change it
export interface SavedAsset extends StandaloneAsset {
  row_id: number;
  tmdb_id: string;
  library_title: string;
  edition: string;
  item_type: "movie" | "show";
  item_title: string;
  item_year: number;
  auto_download: boolean;
  last_downloaded: string;
  removed: boolean; // MediUX no longer has it, the applied image is kept
  media_item?: MediaItem; // The item on the media server, when it's found
  changed_images?: ChangedImage[]; // The media servers that now show a different image
}

// The spot of an item that an image of one of its saved sets is for
export interface SavedSetImage {
  set_id: string;
  set_type: string;
  creator: string;
  type: ImageFile["type"];
  season_number?: number;
  episode_number?: number;
}

// A standalone image for a Download Queue job
export interface QueuedAsset extends StandaloneAsset {
  auto_download: boolean;
}

// The spot an image is for, like season 2's poster or S01E03's titlecard
export const imageSpot = (image: Pick<ImageFile, "type" | "season_number" | "episode_number">) =>
  [image.type, image.season_number ?? "-", image.episode_number ?? "-"].join("|");
