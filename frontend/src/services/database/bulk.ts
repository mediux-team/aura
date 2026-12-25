import apiClient from "@/services/api-client";
import { ReturnErrorMessage } from "@/services/api-error-return";
import type { AutodownloadResult } from "@/services/database/autodownload-force-check";

import { log } from "@/lib/logger";

import type { APIResponse } from "@/types/api/api-response";
import type { BackgroundTask } from "@/types/tasks";

// The Bulk Edit actions the server runs
export type BulkEditAction =
  | "redownload"
  | "recheck"
  | "auto_download_on"
  | "auto_download_off"
  | "apply_labels_tags"
  | "notify_new_sets_on"
  | "notify_new_sets_off"
  | "apply_again"
  | "keep_current"
  | "delete";

export interface BulkEditItem {
  tmdb_id: string;
  library_title: string;
  edition: string;
}

// What a Bulk Edit action did
export interface BulkEditResult {
  action: BulkEditAction;
  done: number; // Items the action was done for
  skipped?: number; // Items without changed images, for apply_again and keep_current
  rechecks?: { title: string; result: AutodownloadResult }[]; // The result of each item's check, for recheck
}

// Runs a Bulk Edit action on the saved items as one background task, followed with the tasks stream
export const BulkEditSavedSets = async (
  action: BulkEditAction,
  items: BulkEditItem[]
): Promise<APIResponse<{ task: BackgroundTask<BulkEditResult> }>> => {
  log("INFO", "API - DB", "Bulk Edit", `Starting ${action} for ${items.length} saved items`);
  try {
    const response = await apiClient.post<APIResponse<{ task: BackgroundTask<BulkEditResult> }>>(`/db/bulk`, {
      action,
      items,
    });
    if (response.data.status === "error") {
      throw new Error(response.data.error?.message || "Unknown error starting the Bulk Edit action");
    }
    return response.data;
  } catch (error) {
    log(
      "ERROR",
      "API - DB",
      "Bulk Edit",
      `Failed to start the Bulk Edit action: ${error instanceof Error ? error.message : "Unknown error"}`
    );
    return ReturnErrorMessage<{ task: BackgroundTask<BulkEditResult> }>(error);
  }
};

// The Bulk Edit actions for the Media Items page
export type MediaItemsBulkAction =
  "ignore_always" | "ignore_until_new_set" | "stop_ignoring" | "notify_new_sets_on" | "notify_new_sets_off";

// What a Media Items Bulk Edit action did
export interface MediaItemsBulkResult {
  action: MediaItemsBulkAction;
  done: number; // Items the action was done for
  skipped: number; // Saved items when ignoring, items that aren't saved when notifying
}

const mediaItemsRequest = async (
  what: string,
  path: string,
  body?: unknown
): Promise<APIResponse<{ task: BackgroundTask<MediaItemsBulkResult> }>> => {
  try {
    const response = await apiClient.post<APIResponse<{ task: BackgroundTask<MediaItemsBulkResult> }>>(path, body);
    if (response.data.status === "error") {
      throw new Error(response.data.error?.message || `Unknown error: ${what}`);
    }
    return response.data;
  } catch (error) {
    log(
      "ERROR",
      "API - DB",
      "Bulk Edit",
      `Failed to ${what}: ${error instanceof Error ? error.message : "Unknown error"}`
    );
    return ReturnErrorMessage<{ task: BackgroundTask<MediaItemsBulkResult> }>(error);
  }
};

// Runs a Bulk Edit action on the media items as one background task, followed with the tasks stream
export const BulkEditMediaItems = (action: MediaItemsBulkAction, items: BulkEditItem[]) =>
  mediaItemsRequest("start the Media Items Bulk Edit action", `/db/items/bulk`, { action, items });

// Stops the running Media Items Bulk Edit action, the items already done stay changed
export const CancelBulkEditMediaItems = () =>
  mediaItemsRequest("cancel the Media Items Bulk Edit action", `/db/items/bulk/cancel`);
