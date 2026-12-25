import apiClient from "@/services/api-client";
import { ReturnErrorMessage } from "@/services/api-error-return";

import { log } from "@/lib/logger";

import type { APIResponse } from "@/types/api/api-response";
import type { ChangedImagesAction } from "@/types/media-and-posters/changed-image";
import type { SavedAsset } from "@/types/media-and-posters/standalone";

interface SavedAssetsChange {
  row_ids: number[];
  auto_download: boolean;
}

// GetSavedAssets gets the saved standalone images, every one or only an item's
export const GetSavedAssets = async (item?: {
  tmdb_id: string;
  library_title: string;
  edition?: string;
}): Promise<APIResponse<{ assets: SavedAsset[] }>> => {
  try {
    const response = await apiClient.get<APIResponse<{ assets: SavedAsset[] }>>(`/db/assets`, {
      params: item ? { tmdb_id: item.tmdb_id, library_title: item.library_title, edition: item.edition ?? "" } : {},
    });
    if (response.data.status === "error") {
      throw new Error(response.data.error?.message || "Unknown error getting the saved standalone images");
    }
    return response.data;
  } catch (error) {
    log("ERROR", "API - DB", "Saved Standalone Images", "Failed to get the saved standalone images", error);
    return ReturnErrorMessage<{ assets: SavedAsset[] }>(error);
  }
};

// SetSavedAssetsAutoDownload turns Auto Download on or off for saved standalone images
export const SetSavedAssetsAutoDownload = async (
  rowIDs: number[],
  autoDownload: boolean
): Promise<APIResponse<SavedAssetsChange>> => {
  try {
    const response = await apiClient.patch<APIResponse<SavedAssetsChange>>(`/db/assets`, {
      row_ids: rowIDs,
      auto_download: autoDownload,
    });
    if (response.data.status === "error") {
      throw new Error(response.data.error?.message || "Unknown error changing the standalone images' Auto Download");
    }
    return response.data;
  } catch (error) {
    log("ERROR", "API - DB", "Saved Standalone Images", "Failed to change Auto Download", error);
    return ReturnErrorMessage<SavedAssetsChange>(error);
  }
};

// DeleteSavedAssets removes saved standalone images, they stay on the media server
export const DeleteSavedAssets = async (rowIDs: number[]): Promise<APIResponse<SavedAssetsChange>> => {
  try {
    const response = await apiClient.post<APIResponse<SavedAssetsChange>>(`/db/assets/delete`, {
      row_ids: rowIDs,
      auto_download: false,
    });
    if (response.data.status === "error") {
      throw new Error(response.data.error?.message || "Unknown error deleting the saved standalone images");
    }
    return response.data;
  } catch (error) {
    log("ERROR", "API - DB", "Saved Standalone Images", "Failed to delete the saved standalone images", error);
    return ReturnErrorMessage<SavedAssetsChange>(error);
  }
};

// ChangedSavedAssets applies the standalone images that changed on a media server again, or keeps the current images
export const ChangedSavedAssets = async (
  action: ChangedImagesAction,
  rowIDs: number[]
): Promise<APIResponse<{ done: number; warnings?: string[] }>> => {
  try {
    const response = await apiClient.post<APIResponse<{ done: number; warnings?: string[] }>>(`/db/assets/changed`, {
      action,
      row_ids: rowIDs,
    });
    if (response.data.status === "error") {
      throw new Error(response.data.error?.message || "Unknown error changing the standalone images");
    }
    return response.data;
  } catch (error) {
    log("ERROR", "API - DB", "Saved Standalone Images", `Failed to run ${action}`, error);
    return ReturnErrorMessage<{ done: number; warnings?: string[] }>(error);
  }
};
