import apiClient from "@/services/api-client";
import { ReturnErrorMessage } from "@/services/api-error-return";

import { log } from "@/lib/logger";

import type { APIResponse } from "@/types/api/api-response";
import type { SavedAsset, SavedSetImage, StandaloneAsset } from "@/types/media-and-posters/standalone";

export interface ItemStandaloneResponse {
  assets: StandaloneAsset[]; // MediUX's standalone images for the item
  saved: SavedAsset[]; // The item's saved standalone images
  set_images: SavedSetImage[]; // The spots the item's saved sets have an image for
  incomplete: boolean; // Some season images couldn't be loaded and aren't in assets
  failed_seasons: number[]; // The seasons that couldn't be loaded, empty with incomplete when it's all of them
}

// GetItemStandaloneAssets gets the images MediUX has for an item that aren't in a set, and the ones saved for it
export const GetItemStandaloneAssets = async (
  tmdbID: string,
  itemType: string,
  itemLibraryTitle: string,
  edition: string = ""
): Promise<APIResponse<ItemStandaloneResponse>> => {
  try {
    const response = await apiClient.get<APIResponse<ItemStandaloneResponse>>(`/mediux/standalone/item`, {
      params: { tmdb_id: tmdbID, item_type: itemType, item_library_title: itemLibraryTitle, edition },
    });
    if (response.data.status === "error") {
      throw new Error(response.data.error?.message || "Unknown error getting the standalone images");
    }
    return response.data;
  } catch (error) {
    log("ERROR", "API - MediUX", "Standalone Images", "Failed to get the standalone images", error);
    return ReturnErrorMessage<ItemStandaloneResponse>(error);
  }
};
