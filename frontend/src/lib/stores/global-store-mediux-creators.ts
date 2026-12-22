import { GetMediuxAccount, type MediuxAccountStatus } from "@/services/mediux/account";
import { GetFollowedAndHiddenCreators } from "@/services/mediux/get-followed-hidden-creators";
import { create } from "zustand";

import type { MediuxCreatorInfo } from "@/types/mediux/mediux-creator-follow-hide";

interface MediuxCreatorsStore {
  account: MediuxAccountStatus | null; // Null until it's loaded
  creators: MediuxCreatorInfo[] | null; // The creators you follow and hide, null until they're loaded
  setAccount: (account: MediuxAccountStatus) => void;
  setCreators: (creators: MediuxCreatorInfo[]) => void;
  loadAccount: () => Promise<MediuxAccountStatus | undefined>;
  loadCreators: () => Promise<void>;
}

// The MediUX account aura is signed in to and its creators, shared so a change shows everywhere at once
export const useMediuxCreatorsStore = create<MediuxCreatorsStore>()((set) => ({
  account: null,
  creators: null,
  setAccount: (account) => set({ account }),
  setCreators: (creators) => set({ creators }),
  loadAccount: async () => {
    const response = await GetMediuxAccount();
    if (response.status !== "success" || !response.data) return undefined;
    set({ account: response.data });
    return response.data;
  },
  loadCreators: async () => {
    const response = await GetFollowedAndHiddenCreators();
    // A failed request keeps the creators already loaded
    set((state) => ({
      creators: response.status === "success" ? (response.data?.creators ?? []) : (state.creators ?? []),
    }));
  },
}));
