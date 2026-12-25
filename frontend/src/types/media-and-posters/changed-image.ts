import type { ImageFile } from "@/types/media-and-posters/sets";

// A saved image that a media server now shows a different image for
export interface ChangedImage {
  type: ImageFile["type"];
  season_number?: number;
  episode_number?: number;
  server_id: string;
  server_name: string;
  server_type: string; // Like Plex
  changed_at: string; // When aura found the different image
}

// What to do with the changed images
export type ChangedImagesAction = "apply_again" | "keep_current";
