import { EyeOff, Heart, X } from "lucide-react";

import { Link } from "react-router";

import { CreatorSearchInput } from "@/components/settings-onboarding/FavoriteCreators";
import { PreferenceCard, PreferenceRow } from "@/components/settings-onboarding/preference-card";
import { CreatorAvatar } from "@/components/shared/creator-avatar";
import { CreatorBackdrop } from "@/components/shared/creator-backdrop";
import { FavoriteRankBadge } from "@/components/shared/favorite-rank-badge";
import { MediuxLink } from "@/components/shared/mediux-link";

import { useUserPreferencesStore } from "@/lib/stores/global-user-preferences";

import { useCreatorRelationship } from "@/hooks/use-creator-relationship";

import type { MediuxCreatorInfo } from "@/types/mediux/mediux-creator-follow-hide";

const sameName = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();
const byName = (a: MediuxCreatorInfo, b: MediuxCreatorInfo) => a.username.localeCompare(b.username);

// The creators you follow and hide on MediUX, changed here or on MediUX
export function FollowedHiddenCreatorsCard() {
  const { creators, saving, change, signInDialog } = useCreatorRelationship();
  const hidden = creators?.filter((creator) => creator.hide).sort(byName) ?? null;
  const following = creators?.filter((creator) => creator.follow && !creator.hide).sort(byName) ?? null;
  const isIn = (list: MediuxCreatorInfo[] | null) => (username: string) =>
    (list ?? []).some((creator) => sameName(creator.username, username));

  return (
    <PreferenceCard
      icon={Heart}
      title="Followed and Hidden Creators"
      description={
        <>
          Saved to your <MediuxLink /> account.
        </>
      }
      help="Changes you make on MediUX show here within 5 minutes. A creator can be followed or hidden, not both."
    >
      <PreferenceRow
        label="Following"
        help={
          <>
            They're always favorite creators. <MediuxLink /> tells a creator the first time you follow them, and allows
            50 changes a day.
          </>
        }
        stacked
      >
        <div className="space-y-3">
          <CreatorSearchInput
            isListed={isIn(following)}
            onAdd={(username) => change(username, "follow")}
            ariaLabel="Follow a creator"
            placeholder="Follow a creator by MediUX username"
          />
          <CreatorList
            creators={following}
            icon={<Heart className="h-4 w-4 fill-pink-500 text-pink-500" aria-hidden />}
            empty="You don't follow any creators on MediUX."
            removeLabel={(username) => `Unfollow ${username}`}
            disabled={saving}
            onRemove={(username) => change(username, "none")}
          />
        </div>
      </PreferenceRow>

      <PreferenceRow
        label="Hidden"
        help="Their sets are hidden on the Media Item and Collection pages and left out of new set alerts, and they're never used as favorite creators."
        stacked
      >
        <div className="space-y-3">
          <CreatorSearchInput
            isListed={isIn(hidden)}
            onAdd={(username) => change(username, "hide")}
            ariaLabel="Hide a creator"
            placeholder="Hide a creator by MediUX username"
          />
          <CreatorList
            creators={hidden}
            icon={<EyeOff className="h-4 w-4 text-muted-foreground" aria-hidden />}
            empty="You don't hide any creators on MediUX."
            removeLabel={(username) => `Stop hiding ${username}`}
            disabled={saving}
            onRemove={(username) => change(username, "none")}
          />
        </div>
      </PreferenceRow>
      {signInDialog}
    </PreferenceCard>
  );
}

// The creators in a list from MediUX, each linking to their page
function CreatorList({
  creators,
  icon,
  empty,
  removeLabel,
  disabled,
  onRemove,
}: {
  creators: MediuxCreatorInfo[] | null;
  icon: React.ReactNode;
  empty: string;
  removeLabel: (username: string) => string;
  disabled: boolean;
  onRemove: (username: string) => void;
}) {
  const favoriteCreators = useUserPreferencesStore((state) => state.favoriteCreators);
  if (creators === null) return <p className="text-sm text-muted-foreground">Loading...</p>;
  if (creators.length === 0) return <p className="text-sm text-muted-foreground">{empty}</p>;
  // Favorite creators first, by rank
  const rank = (username: string) => {
    const index = favoriteCreators.findIndex((name) => sameName(name, username));
    return index === -1 ? favoriteCreators.length : index;
  };
  const sorted = [...creators].sort((a, b) => rank(a.username) - rank(b.username));
  return (
    <ul className="flex flex-wrap gap-2">
      {sorted.map((creator) => (
        <li
          key={creator.id || creator.username}
          className="relative isolate flex items-center overflow-hidden rounded-md text-sm ring-1 ring-border/60 ring-inset"
        >
          <CreatorBackdrop username={creator.username} className="w-4/5" />
          <Link
            to={`/creator/${creator.username}`}
            className="flex items-center gap-2 rounded-l-md py-1 pr-1.5 pl-1 hover:text-primary"
          >
            <CreatorAvatar username={creator.username} className="h-6 w-6 shrink-0" iconClassName="h-3.5 w-3.5" />
            <span className="max-w-40 truncate">{creator.username}</span>
            <FavoriteRankBadge username={creator.username} />
            {icon}
          </Link>
          <button
            type="button"
            disabled={disabled}
            aria-label={removeLabel(creator.username)}
            title={removeLabel(creator.username)}
            onClick={() => onRemove(creator.username)}
            className="flex h-8 w-7 cursor-pointer items-center justify-center rounded-r-md text-muted-foreground hover:bg-muted hover:text-foreground disabled:cursor-not-allowed disabled:opacity-50"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </li>
      ))}
    </ul>
  );
}
