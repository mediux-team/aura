import apiClient from "@/services/api-client";
import { ReturnErrorMessage } from "@/services/api-error-return";
import type { GetFollowedAndHiddenCreators_Response } from "@/services/mediux/get-followed-hidden-creators";

import type { APIResponse } from "@/types/api/api-response";

// A creator is followed or hidden on MediUX, not both
export type CreatorRelationship = "follow" | "hide" | "none";

// SetCreatorRelationship follows or hides a creator on MediUX, and returns every creator you follow or hide
export const SetCreatorRelationship = async (
  username: string,
  relationship: CreatorRelationship
): Promise<APIResponse<GetFollowedAndHiddenCreators_Response>> => {
  try {
    const response = await apiClient.post<APIResponse<GetFollowedAndHiddenCreators_Response>>(
      `/mediux/creators/follow-hide`,
      { username, relationship }
    );
    return response.data;
  } catch (error) {
    return ReturnErrorMessage<GetFollowedAndHiddenCreators_Response>(error);
  }
};
