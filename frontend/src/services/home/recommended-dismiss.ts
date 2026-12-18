import apiClient from "@/services/api-client";
import { ReturnErrorMessage } from "@/services/api-error-return";

import { log } from "@/lib/logger";

import type { APIResponse } from "@/types/api/api-response";
import type { HomeRecommendedSet, RecommendedSetDismissal } from "@/types/home";

// Undo can run after the user has changed filters or navigated to the other view.
export const RECOMMENDATIONS_CHANGED = "recommendations-changed";

// The set's item and ID, and how it's dismissed
const dismissalBody = (set: HomeRecommendedSet, how: RecommendedSetDismissal) => ({
  tmdb_id: set.item.tmdb_id,
  library_title: set.item.library_title,
  edition: set.item.edition ?? "",
  set_id: set.set_id,
  how,
});

// changeDismissal dismisses a recommended set, or restores one
const changeDismissal = async (
  action: "dismiss" | "restore",
  set: HomeRecommendedSet,
  how: RecommendedSetDismissal
): Promise<APIResponse<{ result: string }>> => {
  try {
    log("INFO", "API - Dashboard", "Recommended Sets", `${action} set ${set.set_id}`, { how });
    const response = await apiClient.post<APIResponse<{ result: string }>>(
      `/home/recommended-sets/${action}`,
      dismissalBody(set, how)
    );
    if (response.data.status === "error") {
      throw new Error(response.data.error?.message || `Unknown error trying to ${action} the set`);
    }
    window.dispatchEvent(new Event(RECOMMENDATIONS_CHANGED));
    return response.data;
  } catch (error) {
    log("ERROR", "API - Dashboard", "Recommended Sets", `Error trying to ${action} the set`, { error });
    return ReturnErrorMessage<{ result: string }>(error);
  }
};

export const DismissRecommendedSet = (set: HomeRecommendedSet, how: RecommendedSetDismissal) =>
  changeDismissal("dismiss", set, how);

export const RestoreRecommendedSet = (set: HomeRecommendedSet, how: RecommendedSetDismissal) =>
  changeDismissal("restore", set, how);
