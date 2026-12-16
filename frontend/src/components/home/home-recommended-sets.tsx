import { Clock } from "lucide-react";

import { Link } from "react-router";

import { HomeCarousel, HomeCarouselItem } from "@/components/home/home-carousel";
import { NewSetImage, badgeClass, cardClass } from "@/components/home/home-new-sets";
import { FavoriteRankBadge } from "@/components/shared/favorite-rank-badge";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import type { CarouselApi } from "@/components/ui/carousel";

import { cn } from "@/lib/cn";
import { useMediaStore } from "@/lib/stores/global-store-media-store";

import type { HomeRecommendedSet, HomeRecommendedSets as HomeRecommendedSetsData } from "@/types/home";
import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";
import { DOWNLOAD_IMAGE_TYPE_OPTIONS } from "@/types/ui-options";

// The image types' names, like Square Art
const typeLabels = (types: string[]) =>
  types.map((type) => DOWNLOAD_IMAGE_TYPE_OPTIONS.find((option) => option.value === type)?.label ?? type).join(", ");

// One recommended set, opening its item's page at the set
export function RecommendedSetCard({ set }: { set: HomeRecommendedSet }) {
  const setMediaItem = useMediaStore((state) => state.setMediaItem);
  const fills = typeLabels(set.fills);

  return (
    <div className="flex w-full flex-col gap-1">
      <Link
        to={`/media-item/#set-${encodeURIComponent(set.set_id)}`}
        onClick={() => setMediaItem(set.item as MediaItem)}
        title={set.set_title}
        className={cardClass}
      >
        <div className="relative overflow-hidden rounded-xl bg-secondary/40 shadow-md shadow-black/30 ring-1 ring-white/5 transition duration-300 group-hover:-translate-y-1 group-hover:ring-[var(--primary-dynamic)]/60">
          <NewSetImage set={{ image: set.image, item: set.item, in_library: true }} />
          {set.set_type === "collection" && (
            <div className="absolute inset-x-1.5 top-1.5 flex flex-wrap gap-1">
              <span className={cn(badgeClass, "text-violet-300")}>Collection Set</span>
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
