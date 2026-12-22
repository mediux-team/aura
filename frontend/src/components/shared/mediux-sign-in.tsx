import {
  CancelMediuxSignIn,
  type MediuxAccountStatus,
  type MediuxPendingSignIn,
  StartMediuxSignIn,
} from "@/services/mediux/account";
import { toast } from "sonner";

import { useEffect, useState } from "react";

import { MediuxLink } from "@/components/shared/mediux-link";
import { MediuxLogo } from "@/components/shared/mediux-logo";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";

import { useMediuxCreatorsStore } from "@/lib/stores/global-store-mediux-creators";

// How often aura is asked if the code was approved
const SIGN_IN_POLL_MS = 3000;

// Gets a code from MediUX and opens the page to approve it
export function useStartMediuxSignIn() {
  const setAccount = useMediuxCreatorsStore((state) => state.setAccount);
  const [starting, setStarting] = useState(false);
  const signIn = async () => {
    setStarting(true);
    const resp = await StartMediuxSignIn();
    setStarting(false);
    if (resp.status !== "success" || !resp.data?.pending) {
      toast.error(resp.error?.message || "Couldn't get a sign in code from MediUX");
      return undefined;
    }
    setAccount(resp.data);
    window.open(resp.data.pending.verification_uri_complete, "_blank", "noopener,noreferrer");
    return resp.data.pending.user_code;
  };
  return { starting, signIn };
}

// The code to approve on MediUX. It asks aura until the code is approved, denied or runs out.
export function MediuxSignInCode({
  pending,
  onDone,
}: {
  pending: MediuxPendingSignIn;
  onDone?: (account: MediuxAccountStatus, userCode: string) => void;
}) {
  const setAccount = useMediuxCreatorsStore((state) => state.setAccount);
  const loadAccount = useMediuxCreatorsStore((state) => state.loadAccount);
  const loadCreators = useMediuxCreatorsStore((state) => state.loadCreators);
  const [cancelling, setCancelling] = useState(false);

  useEffect(() => {
    const interval = setInterval(async () => {
      const status = await loadAccount();
      if (!status || status.pending) return;
      clearInterval(interval);
      if (status.error) toast.error(status.error);
      else if (status.connected) {
        toast.success(`Signed in to MediUX as ${status.username}`);
        void loadCreators();
      }
      onDone?.(status, pending.user_code);
    }, SIGN_IN_POLL_MS);
    return () => clearInterval(interval);
  }, [pending.user_code, loadAccount, loadCreators, onDone]);

  const cancel = async () => {
    setCancelling(true);
    const resp = await CancelMediuxSignIn();
    setCancelling(false);
    if (resp.status !== "success" || !resp.data) {
      toast.error(resp.error?.message || "Couldn't stop the sign in");
      return;
    }
    setAccount(resp.data);
  };

  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm text-muted-foreground">Approve aura on MediUX with this code. It works for 10 minutes.</p>
      <span className="font-mono text-2xl font-semibold tracking-widest">{pending.user_code}</span>
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" asChild size="sm" className="cursor-pointer">
          <a href={pending.verification_uri_complete} target="_blank" rel="noopener noreferrer">
            Open MediUX
            <MediuxLogo className="size-3.5" />
          </a>
        </Button>
        <Button variant="outline" size="sm" disabled={cancelling} onClick={cancel} className="cursor-pointer">
          Cancel
        </Button>
      </div>
    </div>
  );
}

// Asks to sign in to MediUX, or again to allow following and hiding creators
export function MediuxSignInDialog({
  open,
  onClose,
  onAllowed,
}: {
  open: boolean;
  onClose: () => void;
  onAllowed: () => void; // Signed in, and aura may follow and hide creators
}) {
  const account = useMediuxCreatorsStore((state) => state.account);
  const setAccount = useMediuxCreatorsStore((state) => state.setAccount);
  const { starting, signIn } = useStartMediuxSignIn();
  const [refused, setRefused] = useState(false);
  // The code this dialog asked for. One from another tab or device is shown, but doesn't make the change here.
  const [ownCode, setOwnCode] = useState<string | undefined>();
  const again = account?.connected || account?.needs_reconnect;

  // Closing it stops the sign in, so a later approval doesn't change the account unnoticed
  const close = () => {
    setRefused(false);
    if (account?.pending && account.pending.user_code === ownCode) {
      void CancelMediuxSignIn().then((resp) => {
        if (resp.status === "success" && resp.data) setAccount(resp.data);
      });
    }
    onClose();
  };

  const finish = (status: MediuxAccountStatus, userCode: string) => {
    if (status.error) return;
    if (status.can_manage_creators) {
      if (userCode === ownCode) onAllowed();
      else onClose();
    } else setRefused(true);
  };

  return (
    <Dialog open={open} onOpenChange={(next) => !next && close()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{again ? "Sign in to MediUX again" : "Sign in to MediUX"}</DialogTitle>
          <DialogDescription>
            {account?.connected ? (
              <>
                aura needs your permission on <MediuxLink /> to follow and hide creators for you. You only have to do
                this once.
              </>
            ) : (
              <>
                Creators are followed and hidden on your <MediuxLink /> account, so aura has to be signed in to it.
              </>
            )}
          </DialogDescription>
        </DialogHeader>
        {account?.pending ? (
          <MediuxSignInCode pending={account.pending} onDone={finish} />
        ) : (
          <div className="flex flex-col gap-3">
            {refused && (
              <p className="text-sm text-destructive">
                You&apos;re signed in, but aura wasn&apos;t allowed to follow and hide creators. Sign in again and allow
                it on MediUX.
              </p>
            )}
            {account?.error && <p className="text-sm text-destructive">{account.error}</p>}
            <Button
              size="sm"
              disabled={starting}
              onClick={async () => setOwnCode(await signIn())}
              className="cursor-pointer sm:self-start"
            >
              {starting ? "Getting a code..." : "Sign In to MediUX"}
            </Button>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
