import { DismissRecommendedSet, RestoreRecommendedSet } from "@/services/home/recommended-dismiss";
import { Ban, Clock, EyeOff, History, MoreHorizontal, RotateCcw } from "lucide-react";
import { toast } from "sonner";

import { useState } from "react";
import { Link } from "react-router";

import { HomeCarousel, HomeCarouselItem } from "@/components/home/home-carousel";
import { NewSetImage, badgeClass, cardClass } from "@/components/home/home-new-sets";
import { FavoriteRankBadge } from "@/components/shared/favorite-rank-badge";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import type { CarouselApi } from "@/components/ui/carousel";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

import { cn } from "@/lib/cn";
import { useMediaStore } from "@/lib/stores/global-store-media-store";

import type {
  HomeRecommendedSet,
  HomeRecommendedSets as HomeRecommendedSetsData,
  RecommendedSetDismissal,
} from "@/types/home";
import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";
import { DOWNLOAD_IMAGE_TYPE_OPTIONS } from "@/types/ui-options";

// The image types' names, like Square Art
const typeLabels = (types: string[]) =>
  types.map((type) => DOWNLOAD_IMAGE_TYPE_OPTIONS.find((option) => option.value === type)?.label ?? type).join(", ");

// What each way of dismissing is called, and what the toast says after it
const DISMISS_OPTIONS: { how: RecommendedSetDismissal; label: string; done: string; Icon: typeof EyeOff }[] = [
  { how: "set", label: "Dismiss Set", done: "Dismissed the set", Icon: EyeOff },
  {
    how: "until_updated",
    label: "Dismiss Until Updated",
    done: "Dismissed the set until its creator updates it",
    Icon: History,
  },
  { how: "item", label: "Stop Recommending for Item", done: "Stopped recommending sets for", Icon: Ban },
];

// How a dismissed set shows in the Dismissed filter
const DISMISSED_LABELS: Record<RecommendedSetDismissal, string> = {
  set: "Dismissed",
  until_updated: "Until updated",
  item: "Item dismissed",
};

// One colour per dismissal, on the badge and the menu icon
const DISMISSED_COLOURS: Record<RecommendedSetDismissal, string> = {
  set: "text-sky-300",
  until_updated: "text-emerald-300",
  item: "text-rose-300",
};

// The set's menu: the ways to dismiss it, or Restore for a dismissed set. Only Recommended Sets change.
function RecommendedSetMenu({ set }: { set: HomeRecommendedSet }) {
  const [busy, setBusy] = useState(false);

  const change = async (restore: boolean, how: RecommendedSetDismissal, message: string, undo: boolean) => {
    setBusy(true);
    const response = restore ? await RestoreRecommendedSet(set, how) : await DismissRecommendedSet(set, how);
    setBusy(false);
    if (response.status === "error") {
      toast.error(`Couldn't ${restore ? "restore" : "dismiss"} the set: ${response.error?.message || "Unknown error"}`);
      return;
    }
    // Undo does the opposite
    toast.success(message, {
      action: undo
        ? { label: "Undo", onClick: () => void change(!restore, how, restore ? "Dismissed again" : "Restored", false) }
        : undefined,
    });
  };

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          aria-label={`Options for '${set.item.title}' set ${set.set_id}`}
          disabled={busy}
          className="absolute top-1.5 right-1.5 z-10 inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-full bg-black/70 text-white/90 opacity-0 backdrop-blur-sm transition-opacity group-hover/card:opacity-100 hover:text-white focus-visible:opacity-100 data-[state=open]:opacity-100 max-sm:opacity-100"
        >
          <MoreHorizontal className="h-4 w-4" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {set.dismissed ? (
          <DropdownMenuItem
            className="cursor-pointer"
            onClick={() =>
              void change(
                true,
                set.dismissed!,
                set.dismissed === "item" ? `Recommending sets for '${set.item.title}' again` : "Restored the set",
                true
              )
            }
          >
            <RotateCcw />
            {set.dismissed === "item" ? "Resume Recommendations for Item" : "Restore Set"}
          </DropdownMenuItem>
        ) : (
          DISMISS_OPTIONS.map(({ how, label, done, Icon }) => (
            <DropdownMenuItem
              key={how}
              className="cursor-pointer"
              onClick={() => void change(false, how, how === "item" ? `${done} '${set.item.title}'` : done, true)}
            >
              <Icon className={DISMISSED_COLOURS[how]} />
              {label}
            </DropdownMenuItem>
          ))
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// One recommended set, opening its item's page at the set.
export function RecommendedSetCard({ set }: { set: HomeRecommendedSet }) {
  const setMediaItem = useMediaStore((state) => state.setMediaItem);
  const fills = typeLabels(set.fills);

  return (
    <div className="group/card relative flex w-full flex-col gap-1">
      <RecommendedSetMenu set={set} />
      <Link
        to={`/media-item/#set-${encodeURIComponent(set.set_id)}`}
        onClick={() => setMediaItem(set.item as MediaItem)}
        title={set.set_title}
        className={cardClass}
      >
        <div className="relative overflow-hidden rounded-xl bg-secondary/40 shadow-md shadow-black/30 ring-1 ring-white/5 transition duration-300 group-hover:-translate-y-1 group-hover:ring-[var(--primary-dynamic)]/60">
          <NewSetImage set={{ image: set.image, item: set.item, in_library: true }} />
          {(set.set_type === "collection" || set.dismissed) && (
            <div className="absolute inset-x-1.5 top-1.5 flex flex-wrap gap-1 pr-8">
              {set.set_type === "collection" && (
                <span className={cn(badgeClass, "text-violet-300")}>Collection Set</span>
              )}
              {set.dismissed && (
                <span className={cn(badgeClass, DISMISSED_COLOURS[set.dismissed])}>
                  {DISMISSED_LABELS[set.dismissed]}
                </span>
              )}
            </div>
          )}
        </div>
        <div className="flex min-w-0 flex-col gap-1 px-0.5">
          <span
            title={set.item.title}
            className="truncate text-[13px] leading-snug font-semibold transition-colors group-hover:text-[var(--primary-dynamic)] sm:text-sm"
          >
            {set.item.title}
          </span>
          {/* The types the item is missing that this set has */}
          <span
            className="flex min-w-0 items-center gap-1 text-xs text-amber-300"
            title={`Has ${fills}, which the item is missing`}
          >
            <Clock className="h-3 w-3 shrink-0" aria-hidden />
            <span className="truncate">{fills}</span>
          </span>
        </div>
      </Link>

      {/* The creator, opening their page */}
      <Link
        to={`/creator/${set.set_creator}`}
        className="flex min-w-0 items-center gap-1.5 self-start px-0.5 text-xs text-muted-foreground hover:text-foreground hover:underline"
      >
        <Avatar className="h-4 w-4 shrink-0">
          <AvatarImage src={`/api/images/mediux/avatar?username=${set.set_creator}`} />
          <AvatarFallback className="text-[8px]">{set.set_creator.slice(0, 1).toUpperCase()}</AvatarFallback>
        </Avatar>
        <span className="truncate">{set.set_creator}</span>
        <FavoriteRankBadge username={set.set_creator} />
      </Link>
    </div>
  );
}

// Sets with images of the types your saved items are missing, in a carousel
export function HomeRecommendedSets({
  recommendedSets,
  setApi,
}: {
  recommendedSets: HomeRecommendedSetsData;
  setApi: (api: CarouselApi) => void;
}) {
  if (recommendedSets.sets.length === 0) {
    return (
      <p className="text-sm text-muted-foreground">No sets have the image types your saved items are missing yet.</p>
    );
  }
  return (
    <HomeCarousel setApi={setApi}>
      {recommendedSets.sets.map((set) => (
        <HomeCarouselItem key={`${set.item.library_title}|${set.item.tmdb_id}|${set.set_id}`}>
          <RecommendedSetCard set={set} />
        </HomeCarouselItem>
      ))}
    </HomeCarousel>
  );
}
