import { formatImageTypeLabel, joinNames } from "@/helper/format-image-type";
import { makePlural } from "@/helper/make_plural";
import { AddItemToDownloadQueue } from "@/services/downloads/queue-add";
import { GetItemStandaloneAssets } from "@/services/mediux/get-item-standalone";
import { Check, Clock, Download, RotateCw, TriangleAlert, User } from "lucide-react";
import { toast } from "sonner";

import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router";

import { AssetImage } from "@/components/shared/asset-image";
import { FavoriteRankBadge } from "@/components/shared/favorite-rank-badge";
import { PopoverHelp } from "@/components/shared/popover-help";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";

import { cn } from "@/lib/cn";
import type { AspectRatio } from "@/lib/image-sizes";

import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";
import { type SavedAsset, type StandaloneAsset, imageSpot } from "@/types/media-and-posters/standalone";

// Title images first, then seasons with the Specials last, then titlecards
const TYPE_ORDER = [
  "poster",
  "backdrop",
  "logo",
  "square_art",
  "thumb",
  "season_poster",
  "season_backdrop",
  "titlecard",
];
const seasonOrder = (season?: number) => (season === undefined ? -1 : season === 0 ? 10_000 : season);
const byImageOrder = (a: StandaloneAsset, b: StandaloneAsset) =>
  TYPE_ORDER.indexOf(a.type) - TYPE_ORDER.indexOf(b.type) ||
  seasonOrder(a.season_number) - seasonOrder(b.season_number) ||
  (a.episode_number ?? 0) - (b.episode_number ?? 0);

const imageAspect = (type: string): AspectRatio => {
  switch (type) {
    case "backdrop":
    case "season_backdrop":
      return "backdrop";
    case "thumb":
      return "thumb";
    case "titlecard":
      return "titlecard";
    case "logo":
      return "logo";
    case "square_art":
      return "square";
    default:
      return "poster";
  }
};

const tileWidth = (aspect: AspectRatio) =>
  aspect === "poster" || aspect === "square" ? "w-32 sm:w-36" : aspect === "logo" ? "w-44 sm:w-52" : "w-56 sm:w-64";

const imageLabel = (image: StandaloneAsset) =>
  formatImageTypeLabel({
    image_type: image.type,
    season_number: image.season_number,
    episode_number: image.episode_number,
  });

// How many failed seasons are named before only their number is shown
const MAX_NAMED_SEASONS = 3;

// What to say when some season images couldn't be loaded
const missingSeasonsText = (seasons: number[]) => {
  if (seasons.length === 0) return "Couldn't load the season images.";
  if (seasons.length > MAX_NAMED_SEASONS) return `Couldn't load the images for ${seasons.length} seasons.`;
  const names = seasons.map((season) => (season === 0 ? "the Specials" : `Season ${season}`));
  return `Couldn't load the images for ${joinNames(names)}.`;
};

// The images MediUX has for a movie or show that aren't in a set, by creator. Each one is saved for its own spot.
export function StandaloneImages({
  mediaItem,
  onLoaded,
  hiddenCreators,
}: {
  mediaItem: MediaItem;
  onLoaded?: (count: number, creators: string[]) => void; // How many standalone images the item has, and by whom
  hiddenCreators?: string[]; // Creators whose images aren't shown
}) {
  const [assets, setAssets] = useState<StandaloneAsset[]>([]);
  const [saved, setSaved] = useState<SavedAsset[]>([]);
  const [queued, setQueued] = useState<Set<string>>(new Set());
  const [picked, setPicked] = useState<StandaloneAsset[] | null>(null);
  // What couldn't be loaded, empty when everything was
  const [problem, setProblem] = useState("");
  const [attempt, setAttempt] = useState(0);
  const [retrying, setRetrying] = useState(false);

  useEffect(() => {
    if (!mediaItem.tmdb_id) return;
    let cancelled = false;
    void GetItemStandaloneAssets(mediaItem.tmdb_id, mediaItem.type, mediaItem.library_title, mediaItem.edition).then(
      (resp) => {
        if (cancelled) return;
        setRetrying(false);
        if (resp.status === "error" || !resp.data) {
          setProblem(`Couldn't load the standalone images. ${resp.error?.message ?? ""}`.trim());
          // A failed retry keeps the images already shown
          if (attempt === 0) onLoaded?.(0, []);
          return;
        }
        setProblem(resp.data.incomplete ? missingSeasonsText(resp.data.failed_seasons ?? []) : "");
        setAssets(resp.data.assets ?? []);
        setSaved(resp.data.saved ?? []);
        const loaded = resp.data.assets ?? [];
        onLoaded?.(loaded.length, [...new Set(loaded.map((asset) => asset.creator))]);
      }
    );
    return () => {
      cancelled = true;
    };
  }, [mediaItem.tmdb_id, mediaItem.type, mediaItem.library_title, mediaItem.edition, onLoaded, attempt]);

  // The seasons and episodes the item has, others are dimmed
  const onServer = useMemo(() => {
    if (mediaItem.type !== "show" || !mediaItem.series?.seasons?.length) return null;
    const spots = new Set<string>();
    for (const season of mediaItem.series.seasons) {
      spots.add(`${season.season_number}`);
      for (const episode of season.episodes ?? []) spots.add(`${season.season_number}|${episode.episode_number}`);
    }
    return spots;
  }, [mediaItem]);
  const inLibrary = (image: StandaloneAsset) => {
    if (!onServer || image.season_number === undefined) return true;
    if (image.type === "titlecard") return onServer.has(`${image.season_number}|${image.episode_number}`);
    return onServer.has(`${image.season_number}`);
  };

  // Each creator's images, the creators in MediUX's order
  const groups = useMemo(() => {
    const byCreator = new Map<string, StandaloneAsset[]>();
    for (const asset of assets) {
      if (hiddenCreators?.includes(asset.creator)) continue;
      const list = byCreator.get(asset.creator) ?? [];
      list.push(asset);
      byCreator.set(asset.creator, list);
    }
    return [...byCreator.entries()].map(([creator, images]) => ({ creator, images: images.sort(byImageOrder) }));
  }, [assets, hiddenCreators]);

  const savedBySpot = useMemo(() => new Map(saved.map((asset) => [imageSpot(asset), asset])), [saved]);

  if (groups.length === 0 && !problem) return null;

  return (
    <section className="mt-8" aria-label="Standalone images">
      <div className="mb-4 flex items-center gap-2">
        <h2 className="text-lg font-semibold sm:text-xl">Standalone images</h2>
        <PopoverHelp ariaLabel="help-standalone-images">
          <p className="mb-2">Images creators uploaded on their own, not in a set.</p>
          <p>
            Each one is saved for its own spot, like Season 2&apos;s poster. Your sets keep the other spots, and Auto
            Download doesn&apos;t replace a standalone image with a set&apos;s.
          </p>
        </PopoverHelp>
      </div>

      {problem && (
        <div
          role="status"
          className="mb-4 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg bg-yellow-500/10 px-3 py-2 text-sm"
        >
          <TriangleAlert className="h-4 w-4 shrink-0 text-yellow-500" />
          <p className="min-w-0 flex-1">{problem}</p>
          <Button
            size="sm"
            variant="outline"
            className="h-7 cursor-pointer"
            disabled={retrying}
            onClick={() => {
              setRetrying(true);
              setAttempt((prev) => prev + 1);
            }}
          >
            <RotateCw className={cn("h-3.5 w-3.5", retrying && "animate-spin")} />
            Try again
          </Button>
        </div>
      )}

      <div className="flex flex-col gap-4">
        {groups.map(({ creator, images }) => (
          <div key={creator} className="rounded-2xl border border-border bg-secondary/40 p-3 sm:p-5">
            <div className="mb-3 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
              <Avatar className="h-5 w-5 rounded-full">
                <AvatarImage src={`/api/images/mediux/avatar?username=${encodeURIComponent(creator)}`} />
                <AvatarFallback>
                  <User className="h-3.5 w-3.5" />
                </AvatarFallback>
              </Avatar>
              <Link to={`/creator/${creator}`} className="truncate font-medium text-foreground/90 hover:underline">
                {creator}
              </Link>
              <FavoriteRankBadge username={creator} />
              <span aria-hidden="true">·</span>
              <span>
                {images.length} {makePlural(images.length, "image")}
              </span>
              {images.length > 1 && (
                <Button
                  size="sm"
                  variant="outline"
                  className="ml-auto h-7 cursor-pointer"
                  onClick={() => setPicked(images.filter(inLibrary))}
                  disabled={!images.some(inLibrary)}
                >
                  <Download className="h-3.5 w-3.5" />
                  Download all
                </Button>
              )}
            </div>

            <div className="flex flex-wrap items-end gap-3">
              {images.map((image) => {
                const aspect = imageAspect(image.type);
                const savedHere = savedBySpot.get(imageSpot(image));
                const isSaved = savedHere?.id === image.id;
                const found = inLibrary(image);
                return (
                  <div key={image.id} className={cn("flex flex-col gap-1.5", tileWidth(aspect))}>
                    <AssetImage
                      image={image}
                      imageType="mediux"
                      aspect={aspect}
                      className={cn("w-full", !found && "opacity-35")}
                    />
                    <div className="flex items-center gap-1.5">
                      <span className="min-w-0 flex-1 truncate text-xs text-muted-foreground" title={imageLabel(image)}>
                        {imageLabel(image)}
                      </span>
                      {isSaved && savedHere?.removed && (
                        <TriangleAlert
                          className="h-3.5 w-3.5 shrink-0 text-amber-500"
                          aria-label="Removed from MediUX"
                        />
                      )}
                      {isSaved ? (
                        <span
                          className="inline-flex h-5 shrink-0 items-center gap-0.5 rounded-full bg-[var(--primary-dynamic)] px-1.5 text-[10px] font-bold text-primary-foreground"
                          title={savedHere?.auto_download ? "Saved, with Auto Download" : "Saved"}
                        >
                          <Check className="h-3 w-3" strokeWidth={3} />
                          Saved
                        </span>
                      ) : queued.has(image.id) ? (
                        <span className="inline-flex shrink-0 items-center gap-0.5 text-[10px] text-muted-foreground">
                          <Clock className="h-3 w-3" />
                          Queued
                        </span>
                      ) : (
                        <Button
                          size="icon"
                          variant="ghost"
                          className="h-6 w-6 shrink-0 cursor-pointer"
                          aria-label={`Download ${imageLabel(image)}`}
                          title={found ? "Download" : "Not in your library"}
                          disabled={!found}
                          onClick={() => setPicked([image])}
                        >
                          <Download className="h-3.5 w-3.5" />
                        </Button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        ))}
      </div>

      <StandaloneDownloadDialog
        key={picked?.map((image) => image.id).join() ?? "closed"}
        mediaItem={mediaItem}
        images={picked}
        savedBySpot={savedBySpot}
        onClose={() => setPicked(null)}
        onQueued={(ids) => setQueued((prev) => new Set([...prev, ...ids]))}
      />
    </section>
  );
}

// Queues the picked standalone images, one for each spot
function StandaloneDownloadDialog({
  mediaItem,
  images,
  savedBySpot,
  onClose,
  onQueued,
}: {
  mediaItem: MediaItem;
  images: StandaloneAsset[] | null;
  savedBySpot: Map<string, SavedAsset>;
  onClose: () => void;
  onQueued: (ids: string[]) => void;
}) {
  const [autoDownload, setAutoDownload] = useState(true);
  const [queuing, setQueuing] = useState(false);
  // The image picked for each spot that has more than one, the first one until another is picked
  const [choice, setChoice] = useState<Record<string, string>>({});
  const bySpot = new Map<string, StandaloneAsset[]>();
  for (const image of images ?? []) bySpot.set(imageSpot(image), [...(bySpot.get(imageSpot(image)) ?? []), image]);
  const shared = [...bySpot.entries()].filter(([, options]) => options.length > 1);
  const list = [...bySpot.entries()].map(
    ([spot, options]) => options.find((image) => image.id === choice[spot]) ?? options[0]
  );
  // Spots that already have another standalone image saved
  const replacing = list.filter((image) => {
    const saved = savedBySpot.get(imageSpot(image));
    return saved && saved.id !== image.id;
  });

  const handleDownload = async () => {
    setQueuing(true);
    const resp = await AddItemToDownloadQueue({
      media_item: mediaItem,
      poster_sets: [],
      source: "download_window",
      assets: list.map((image) => ({ ...image, auto_download: autoDownload })),
    });
    setQueuing(false);
    if (resp.status === "error") {
      toast.error("Couldn't add the standalone images to the Download Queue", { description: resp.error?.message });
      return;
    }
    toast.success(
      `Added ${list.length} standalone ${makePlural(list.length, "image")} for "${mediaItem.title}" to the Download Queue`
    );
    onQueued(list.map((image) => image.id));
    onClose();
  };

  return (
    <Dialog
      open={images !== null}
      onOpenChange={(open) => {
        if (!open && !queuing) onClose();
      }}
    >
      <DialogContent className="sm:max-w-[520px]">
        <DialogHeader>
          <DialogTitle>
            Download {list.length === 1 ? imageLabel(list[0]) : `${list.length} standalone images`}
          </DialogTitle>
          <DialogDescription>
            {list.length === 1
              ? `By ${list[0].creator}. It's saved for this spot only, your sets keep the others.`
              : `By ${list[0]?.creator}. Each one is saved for its own spot, your sets keep the others.`}
          </DialogDescription>
        </DialogHeader>

        {list.length > 1 && <p className="text-sm text-muted-foreground">{list.map(imageLabel).join(", ")}</p>}

        {shared.map(([spot, options]) => (
          <div key={spot} className="flex flex-col gap-2">
            <p className="text-sm">
              {options.length} images for the {imageLabel(options[0])}. Only one can be saved, pick it:
            </p>
            <div className="flex flex-wrap gap-2">
              {options.map((image) => {
                const isPicked = list.includes(image);
                return (
                  <button
                    key={image.id}
                    type="button"
                    aria-label={`Pick this ${imageLabel(image)}`}
                    aria-pressed={isPicked}
                    onClick={() => setChoice((prev) => ({ ...prev, [spot]: image.id }))}
                    className={cn(
                      "relative cursor-pointer rounded-md ring-offset-2 ring-offset-background transition-opacity",
                      imageAspect(image.type) === "poster" || imageAspect(image.type) === "square" ? "w-20" : "w-36",
                      isPicked ? "ring-2 ring-[var(--primary-dynamic)]" : "opacity-60 hover:opacity-100"
                    )}
                  >
                    <AssetImage image={image} imageType="mediux" aspect={imageAspect(image.type)} className="w-full" />
                    {isPicked && (
                      <span className="absolute top-1 right-1 rounded-full bg-[var(--primary-dynamic)] p-0.5 text-primary-foreground">
                        <Check className="h-3 w-3" strokeWidth={3} />
                      </span>
                    )}
                  </button>
                );
              })}
            </div>
          </div>
        ))}

        {replacing.length > 0 && (
          <p className="text-sm text-muted-foreground">
            Replaces the saved standalone {makePlural(replacing.length, "image")} for{" "}
            {replacing.map(imageLabel).join(", ")}.
          </p>
        )}

        <div className="flex items-start justify-between gap-4 rounded-lg border p-3">
          <div className="flex flex-col gap-1">
            <Label htmlFor="standalone-auto-download">Auto Download</Label>
            <span className="text-xs text-muted-foreground">
              Downloads {list.length === 1 ? "it" : "them"} again when the creator updates or replaces{" "}
              {list.length === 1 ? "it" : "them"} on MediUX, and when your media server changes the item.
            </span>
          </div>
          <Switch id="standalone-auto-download" checked={autoDownload} onCheckedChange={setAutoDownload} />
        </div>

        <DialogFooter>
          <DialogClose asChild>
            <Button variant="outline" className="cursor-pointer" disabled={queuing}>
              Cancel
            </Button>
          </DialogClose>
          <Button className="cursor-pointer" onClick={() => void handleDownload()} disabled={queuing}>
            {queuing ? "Adding..." : "Download"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
