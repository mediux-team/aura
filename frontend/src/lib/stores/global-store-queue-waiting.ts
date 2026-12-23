import { GetAllDownloadQueueItems } from "@/services/downloads/queue-get";
import { create } from "zustand";

// The number of Download Queue jobs waiting to download, shown in the navbar, and of all that are left, shown in the browser tab
interface QueueWaitingStore {
  waitingCount: number;
  leftCount: number;
  refreshWaitingCount: () => Promise<void>;
}

export const useQueueWaitingStore = create<QueueWaitingStore>()((set) => ({
  waitingCount: 0,
  leftCount: 0,
  refreshWaitingCount: async () => {
    // Only the totals are needed
    const response = await GetAllDownloadQueueItems(1, 0);
    if (response.status === "success" && response.data) {
      const { all_total: leftCount, processing } = response.data;
      set({ leftCount, waitingCount: Math.max(leftCount - (processing?.length ?? 0), 0) });
    }
  },
}));
