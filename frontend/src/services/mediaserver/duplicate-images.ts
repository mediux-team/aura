import apiClient from "@/services/api-client";
import { ReturnErrorMessage } from "@/services/api-error-return";

import { log } from "@/lib/logger";

import type { APIResponse } from "@/types/api/api-response";
import type { BackgroundTask } from "@/types/tasks";

// An image aura saved that a newer one replaced
export interface DuplicateImage {
  path: string;
  root: string; // The library, or the first folder in the Path images are saved to
  folder: string; // Its folder in the root, with / between folders, empty for the root itself
  name: string;
  size: number; // Bytes
  saved_at: number; // When aura saved it, unix seconds
  reason: "older_copy" | "old_titlecard"; // A newer copy with another file type, or a titlecard for a replaced episode file
  replaced_by: string; // The newer image's file name, or the episode file that replaced the titlecard's
}

// The duplicates the last scan found
export interface DuplicateImages {
  scanned_at?: string; // When the last scan finished, none before the first
  folders_scanned: number;
  unreadable: string[]; // Folders to scan that couldn't be read
  images: DuplicateImage[];
  scan?: BackgroundTask; // The scan running now
}

// What removing duplicates did
export interface RemoveDuplicateImagesResult {
  removed: string[];
  freed: number; // Bytes
  skipped: Record<string, string>; // Not removed, with why
  failed: Record<string, string>; // Couldn't be removed, with the error
}

const request = async <T>(what: string, send: () => Promise<{ data: APIResponse<T> }>): Promise<APIResponse<T>> => {
  try {
    const response = await send();
    if (response.data.status === "error") {
      throw new Error(response.data.error?.message || `Unknown error: ${what}`);
    }
    return response.data;
  } catch (error) {
    log("ERROR", "API - Media Server", "Duplicate Images", `Failed: ${what}`, error);
    return ReturnErrorMessage<T>(error);
  }
};

// GetDuplicateImages gets the last scan's duplicates, and the scan running now
export const GetDuplicateImages = () =>
  request<DuplicateImages>("get the duplicate images", () =>
    apiClient.get<APIResponse<DuplicateImages>>(`/mediaserver/images/duplicates`)
  );

// ScanDuplicateImages starts a scan in the background, or returns the one running
export const ScanDuplicateImages = () =>
  request<{ task: BackgroundTask }>("scan for duplicate images", () =>
    apiClient.post<APIResponse<{ task: BackgroundTask }>>(`/mediaserver/images/duplicates/scan`)
  );

// CancelDuplicateImagesScan stops the running scan, the last scan's duplicates are kept
export const CancelDuplicateImagesScan = () =>
  request<{ task: BackgroundTask }>("cancel the duplicate images scan", () =>
    apiClient.post<APIResponse<{ task: BackgroundTask }>>(`/mediaserver/images/duplicates/scan/cancel`)
  );

// RemoveDuplicateImages removes picked duplicates from the last scan, each is checked again first
export const RemoveDuplicateImages = (paths: string[]) =>
  request<RemoveDuplicateImagesResult>("remove the duplicate images", () =>
    apiClient.post<APIResponse<RemoveDuplicateImagesResult>>(`/mediaserver/images/duplicates/remove`, { paths })
  );
