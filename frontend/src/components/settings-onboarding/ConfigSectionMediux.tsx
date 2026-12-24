import { withoutEmptyFieldErrors } from "@/helper/validation/empty-field-errors";
import { SignOutOfMediux } from "@/services/mediux/account";
import { toast } from "sonner";

import React, { useEffect, useRef, useState } from "react";

import {
  ConnectionStatus,
  PreferenceBlock,
  PreferenceCard,
  PreferenceRow,
} from "@/components/settings-onboarding/preference-card";
import { MediuxLink } from "@/components/shared/mediux-link";
import { MediuxLogoIcon } from "@/components/shared/mediux-logo-icon";
import { MediuxSignInCode, useStartMediuxSignIn } from "@/components/shared/mediux-sign-in";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

import { cn } from "@/lib/cn";
import { useMediuxCreatorsStore } from "@/lib/stores/global-store-mediux-creators";

import type { AppConfigMediux } from "@/types/config/config";

interface ConfigSectionMediuxProps {
  value: AppConfigMediux;
  reconnectRequired?: boolean; // The account status changed while Settings was open
  editing: boolean;
  showActions?: boolean; // Show actions hidden while editing, as Settings is always editable
  hideEmptyFieldErrors?: boolean; // Don't turn the card red for empty fields during setup
  onConnectionVerifiedChange?: (verified: boolean, checking: boolean) => void; // Reports whether the connection has been checked and works
  configAlreadyLoaded: boolean;
  dirtyFields?: Partial<Record<keyof AppConfigMediux, boolean>>;
  onChange: <K extends keyof AppConfigMediux>(field: K, value: AppConfigMediux[K]) => void;
  errorsUpdate?: (errors: Partial<Record<keyof AppConfigMediux, string>>) => void;
}

const QUALITY_OPTIONS = ["optimized", "original"] as const;
const QUALITY_LABELS: Record<(typeof QUALITY_OPTIONS)[number], string> = {
  optimized: "Optimized",
  original: "Original",
};

export const ConfigSectionMediux: React.FC<ConfigSectionMediuxProps> = ({
  value,
  reconnectRequired,
  editing,
  hideEmptyFieldErrors = false,
  onConnectionVerifiedChange,
  dirtyFields = {},
  onChange,
  errorsUpdate,
}) => {
  const prevErrorsRef = useRef<string>("");
  const account = useMediuxCreatorsStore((state) => state.account);
  const setAccount = useMediuxCreatorsStore((state) => state.setAccount);
  const loadAccount = useMediuxCreatorsStore((state) => state.loadAccount);
  const { starting, signIn } = useStartMediuxSignIn();
  const [signingOut, setSigningOut] = useState(false);
  const busy = starting || signingOut;

  // Validation
  const errors = React.useMemo(() => {
    const errs: Partial<Record<keyof AppConfigMediux, string>> = {};
    if (!value.download_quality.trim()) errs.download_quality = "Select a download quality.";
    else if (!QUALITY_OPTIONS.includes(value.download_quality as (typeof QUALITY_OPTIONS)[number]))
      errs.download_quality = "Invalid quality option.";
    return errs;
  }, [value.download_quality]);

  // Errors that turn the card red
  const displayErrors = React.useMemo(
    () =>
      hideEmptyFieldErrors ? withoutEmptyFieldErrors(errors, value as unknown as Record<string, unknown>) : errors,
    [errors, hideEmptyFieldErrors, value]
  );

  // Emit errors upward
  useEffect(() => {
    if (!errorsUpdate) return;
    const serialized = JSON.stringify(errors);
    if (serialized === prevErrorsRef.current) return;
    prevErrorsRef.current = serialized;
    errorsUpdate(errors);
  }, [errors, errorsUpdate]);

  useEffect(() => {
    void loadAccount();
  }, [loadAccount, reconnectRequired]);

  // Signing in is optional, so the card is checked once the account is loaded
  useEffect(() => {
    onConnectionVerifiedChange?.(account !== null, account === null);
  }, [account, onConnectionVerifiedChange]);

  const pending = account?.pending;
  const signOut = async () => {
    setSigningOut(true);
    const resp = await SignOutOfMediux();
    setSigningOut(false);
    if (resp.status !== "success") {
      toast.error(resp.error?.message || "Couldn't sign out of MediUX");
      return;
    }
    if (resp.data) setAccount(resp.data);
  };

  const status = !account ? "unknown" : account.connected ? "ok" : account.needs_reconnect ? "error" : "unknown";

  return (
    <div className="space-y-5">
      <PreferenceCard
        icon={MediuxLogoIcon}
        title="Account"
        help={
          <>
            Optional. Sign in to use the creators you follow and hide on <MediuxLink />, and to follow and hide them
            from aura. aura doesn't need an account for anything else. The creators are on the Creators page in
            Settings.
          </>
        }
        status={
          <ConnectionStatus
            status={status}
            checking={account === null}
            labels={{ ok: "Signed in", error: "Sign in again", unknown: "Not signed in" }}
          />
        }
      >
        <PreferenceBlock>
          {pending ? (
            <MediuxSignInCode pending={pending} />
          ) : account?.connected ? (
            <div className="flex flex-col gap-3">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex items-center gap-2">
                  <Avatar className="h-8 w-8">
                    {/* The avatar from signing in, as accounts without sets aren't in MediUX's list of creators */}
                    <AvatarImage
                      src={
                        account.avatar_id
                          ? `/api/images/mediux/avatar?avatar_id=${encodeURIComponent(account.avatar_id)}&username=${encodeURIComponent(account.username ?? "")}`
                          : `/api/images/mediux/avatar?username=${encodeURIComponent(account.username ?? "")}`
                      }
                      alt=""
                    />
                    <AvatarFallback>{account.username?.slice(0, 1).toUpperCase()}</AvatarFallback>
                  </Avatar>
                  <span className="text-sm">
                    Signed in as <span className="font-medium">{account.username}</span>
                  </span>
                </div>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={!editing || busy}
                  onClick={signOut}
                  className="cursor-pointer"
                >
                  Sign Out
                </Button>
              </div>
              {/* Sign ins from before aura could follow and hide creators */}
              {!account.can_manage_creators && (
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <p className="min-w-0 flex-1 basis-60 text-sm text-muted-foreground">
                    aura can now follow and hide creators for you. Sign in again to allow it.
                  </p>
                  <Button size="sm" disabled={!editing || busy} onClick={signIn} className="cursor-pointer">
                    {starting ? "Getting a code..." : "Sign In Again"}
                  </Button>
                </div>
              )}
              {account.error && <p className="text-sm text-destructive">{account.error}</p>}
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              {account?.needs_reconnect && (
                <p className="text-sm text-destructive">
                  <MediuxLink /> signed aura out of {account.username}. aura keeps using your saved lists. Sign in again
                  to update them.
                </p>
              )}
              {account?.error && <p className="text-sm text-destructive">{account.error}</p>}
              <div className="flex flex-wrap gap-2">
                <Button size="sm" disabled={!editing || busy} onClick={signIn} className="cursor-pointer">
                  {starting ? "Getting a code..." : "Sign In to MediUX"}
                </Button>
                {/* Signing out clears the saved lists */}
                {account?.needs_reconnect && (
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={!editing || busy}
                    onClick={signOut}
                    className="cursor-pointer"
                  >
                    Sign Out
                  </Button>
                )}
              </div>
            </div>
          )}
        </PreferenceBlock>
      </PreferenceCard>

      <PreferenceCard invalid={Object.values(displayErrors).some(Boolean)}>
        <PreferenceRow
          label="Download Quality"
          help="Optimized uses MediUX’s smaller JPG when available. Original keeps the full-quality file. Logos always use the original. If your server can’t read the format, aura converts it to PNG."
          htmlFor="mediux-download-quality-trigger"
          dirty={dirtyFields.download_quality}
          error={errors.download_quality}
          stackOnPhones
        >
          <Select
            disabled={!editing}
            value={value.download_quality}
            onValueChange={(v) => onChange("download_quality", v as AppConfigMediux["download_quality"])}
          >
            <SelectTrigger
              id="mediux-download-quality-trigger"
              className={cn("w-full cursor-pointer sm:w-44", dirtyFields.download_quality && "border-amber-500")}
            >
              <SelectValue placeholder="Select quality..." />
            </SelectTrigger>
            <SelectContent>
              {QUALITY_OPTIONS.map((q) => (
                <SelectItem key={q} value={q} className="cursor-pointer">
                  {QUALITY_LABELS[q]}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </PreferenceRow>
      </PreferenceCard>
    </div>
  );
};
