import { ClearPreloadedItemSets } from "@/services/mediux/get-item-sets";
import { type CreatorRelationship, SetCreatorRelationship } from "@/services/mediux/set-creator-relationship";
import { toast } from "sonner";

import { useEffect, useState } from "react";

import { MediuxSignInDialog } from "@/components/shared/mediux-sign-in";

import { useMediuxCreatorsStore } from "@/lib/stores/global-store-mediux-creators";

const sameName = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();

// The creators you follow and hide on MediUX, with a way to change them.
// signInDialog has to be rendered, it opens when aura isn't allowed to change them yet and then makes the change.
export function useCreatorRelationship() {
  const account = useMediuxCreatorsStore((state) => state.account);
  const creators = useMediuxCreatorsStore((state) => state.creators);
  const setCreators = useMediuxCreatorsStore((state) => state.setCreators);
  const loadAccount = useMediuxCreatorsStore((state) => state.loadAccount);
  const loadCreators = useMediuxCreatorsStore((state) => state.loadCreators);
  const [saving, setSaving] = useState(false);
  // The change waiting for the sign in
  const [waiting, setWaiting] = useState<{ username: string; relationship: CreatorRelationship } | null>(null);

  useEffect(() => {
    void loadAccount();
    void loadCreators();
  }, [loadAccount, loadCreators]);

  const save = async (username: string, relationship: CreatorRelationship) => {
    const before = creators?.find((creator) => sameName(creator.username, username));
    setSaving(true);
    const response = await SetCreatorRelationship(username, relationship);
    setSaving(false);
    if (response.status !== "success" || !response.data) {
      toast.error(response.error?.message || `Couldn't change ${username} on MediUX`, {
        description: response.error?.help,
      });
      // The sign in may have ended
      void loadAccount();
      return;
    }
    setCreators(response.data.creators ?? []);
    // Sets loaded ahead still have the creators from before
    ClearPreloadedItemSets();
    if (relationship === "follow") toast.success(`Following ${username} on MediUX`);
    else if (relationship === "hide") toast.success(`Hid ${username} on MediUX`);
    else toast.success(before?.hide ? `Stopped hiding ${username}` : `Unfollowed ${username} on MediUX`);
  };

  const change = (username: string, relationship: CreatorRelationship) => {
    if (account?.can_manage_creators) void save(username, relationship);
    else setWaiting({ username, relationship });
  };

  const signInDialog = (
    <MediuxSignInDialog
      open={waiting !== null}
      onClose={() => setWaiting(null)}
      onAllowed={() => {
        if (waiting) void save(waiting.username, waiting.relationship);
        setWaiting(null);
      }}
    />
  );

  return { account, creators, saving, change, signInDialog };
}
