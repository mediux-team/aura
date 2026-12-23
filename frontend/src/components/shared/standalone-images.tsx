import { formatImageTypeLabel, joinNames } from "@/helper/format-image-type";
import { makePlural } from "@/helper/make_plural";
import { mediuxSetURL, useMediuxSiteLink } from "@/helper/mediux-links";
import { AddItemToDownloadQueue } from "@/services/downloads/queue-add";
import { GetItemStandaloneAssets } from "@/services/mediux/get-item-standalone";
import { Check, Clock, Download, Loader, Replace, RotateCw, TriangleAlert, User } from "lucide-react";
import { toast } from "sonner";

import { useEffect, useMemo, useRef, useState } from "react";
import { Link } from "react-router";

import { AssetImage } from "@/components/shared/asset-image";
import { imageAspect } from "@/components/shared/compare-images";
import {
  NothingPicked,
  SettingPill,
  SettingsGroup,
  TypeChip,
  panelClass,
  sectionLabelClass,
} from "@/components/shared/download-modal";
import { DownloadPreview } from "@/components/shared/download-modal-preview";
import {
  DownloadWindow,
  DownloadWindowBody,
  DownloadWindowCount,
  DownloadWindowHeader,
  type WindowView,
  useWindowSize,
  windowFooterClass,
} from "@/components/shared/download-window";
import { FavoriteRankBadge } from "@/components/shared/favorite-rank-badge";
import { PopoverHelp } from "@/components/shared/popover-help";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogFooter } from "@/components/ui/dialog";

import { cn } from "@/lib/cn";
import type { AspectRatio } from "@/lib/image-sizes";

import type { MediaItem } from "@/types/media-and-posters/media-item-and-library";
import {
  type SavedAsset,
  type SavedSetImage,
  type StandaloneAsset,
  imageSpot,
} from "@/types/media-and-posters/standalone";
import { DOWNLOAD_IMAGE_TYPE_OPTIONS } from "@/types/ui-options";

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

const tileWidth = (aspect: AspectRatio) =>
  aspect === "poster" || aspect === "square" ? "w-32 sm:w-36" : aspect === "logo" ? "w-44 sm:w-52" : "w-56 sm:w-64";

const imageLabel = (image: StandaloneAsset) =>
  formatImageTypeLabel({
    image_type: image.type,
    season_number: image.season_number,
    episode_number: image.episode_number,
  });

// How many replaced images are named before only their number is shown
const MAX_NAMED_IMAGES = 4;

const replacedNames = (images: StandaloneAsset[]) =>
  images.length > MAX_NAMED_IMAGES ? `${images.length} images` : joinNames(images.map(imageLabel));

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
  imageType,
  version,
}: {
  mediaItem: MediaItem;
  onLoaded?: (assets: StandaloneAsset[], saved: SavedAsset[]) => void; // The item's standalone images, and the saved ones
  hiddenCreators?: string[]; // Creators whose images aren't shown
  imageType?: string; // Only shows the images of this type
  version?: number; // Loads the images again when it changes, like after a download
}) {
  const [assets, setAssets] = useState<StandaloneAsset[]>([]);
  const [saved, setSaved] = useState<SavedAsset[]>([]);
  const [setImages, setSetImages] = useState<SavedSetImage[]>([]);
  const [queued, setQueued] = useState<Set<string>>(new Set());
  const [picked, setPicked] = useState<StandaloneAsset[] | null>(null);
  // What couldn't be loaded, empty when everything was
  const [problem, setProblem] = useState("");
  const [attempt, setAttempt] = useState(0);
  const [retrying, setRetrying] = useState(false);
  const hasLoaded = useRef(false);

  useEffect(() => {
    if (!mediaItem.tmdb_id) return;
    let cancelled = false;
    void GetItemStandaloneAssets(mediaItem.tmdb_id, mediaItem.type, mediaItem.library_title, mediaItem.edition).then(
      (resp) => {
        if (cancelled) return;
        setRetrying(false);
        if (resp.status === "error" || !resp.data) {
          setProblem(`Couldn't load the standalone images. ${resp.error?.message ?? ""}`.trim());
          // A failed reload keeps the images already shown
          if (!hasLoaded.current) onLoaded?.([], []);
          return;
        }
        setProblem(resp.data.incomplete ? missingSeasonsText(resp.data.failed_seasons ?? []) : "");
        setAssets(resp.data.assets ?? []);
        setSaved(resp.data.saved ?? []);
        setSetImages(resp.data.set_images ?? []);
        hasLoaded.current = true;
        onLoaded?.(resp.data.assets ?? [], resp.data.saved ?? []);
      }
    );
    return () => {
      cancelled = true;
    };
  }, [mediaItem.tmdb_id, mediaItem.type, mediaItem.library_title, mediaItem.edition, onLoaded, attempt, version]);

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
      if (imageType && asset.type !== imageType) continue;
      const list = byCreator.get(asset.creator) ?? [];
      list.push(asset);
      byCreator.set(asset.creator, list);
    }
    return [...byCreator.entries()].map(([creator, images]) => ({ creator, images: images.sort(byImageOrder) }));
  }, [assets, hiddenCreators, imageType]);

  const savedBySpot = useMemo(() => new Map(saved.map((asset) => [imageSpot(asset), asset])), [saved]);
  const setImageBySpot = useMemo(() => new Map(setImages.map((image) => [imageSpot(image), image])), [setImages]);

  if (groups.length === 0 && !problem) return null;

  return (
    <section className="mt-8" aria-label="Standalone images">
      <div className="mb-4 flex items-center gap-2">
        <h2 className="text-lg font-semibold sm:text-xl">Standalone images</h2>
        <PopoverHelp ariaLabel="help-standalone-images">
          <p className="mb-2">Images creators uploaded on their own, not in a set.</p>
          <p>
            Each one is saved for its own spot, like Season 2's poster. Your sets keep the other spots, and Auto
            Download doesn't replace a standalone image with a set's.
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
                // Who made the saved image this one would replace
                const replaces = isSaved ? undefined : (savedHere ?? setImageBySpot.get(imageSpot(image)))?.creator;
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
                    {replaces && (
                      <span
                        className="-mt-1 flex items-center gap-1 text-[11px] text-amber-300"
                        title={`You have ${replaces}'s ${imageLabel(image)} saved`}
                      >
                        <Replace className="h-3 w-3 shrink-0" />
                        <span className="truncate">Replaces {replaces}'s</span>
                      </span>
                    )}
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
        setImageBySpot={setImageBySpot}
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
  setImageBySpot,
  onClose,
  onQueued,
}: {
  mediaItem: MediaItem;
  images: StandaloneAsset[] | null;
  savedBySpot: Map<string, SavedAsset>;
  setImageBySpot: Map<string, SavedSetImage>;
  onClose: () => void;
  onQueued: (ids: string[]) => void;
}) {
  const [autoDownload, setAutoDownload] = useState(true);
  const [queuing, setQueuing] = useState(false);
  const { phone } = useWindowSize();
  const mediuxSiteLink = useMediuxSiteLink();
  // Below a wide screen, the options and what downloads are two views
  const [view, setView] = useState<WindowView>("options");
  // The image types turned off, all of them download to start with
  const [skipped, setSkipped] = useState<string[]>([]);
  const toggleType = (type: string) =>
    setSkipped((prev) => (prev.includes(type) ? prev.filter((t) => t !== type) : [...prev, type]));
  // The image picked for each spot that has more than one, the first one until another is picked
  const [choice, setChoice] = useState<Record<string, string>>({});
  const bySpot = new Map<string, StandaloneAsset[]>();
  for (const image of images ?? []) bySpot.set(imageSpot(image), [...(bySpot.get(imageSpot(image)) ?? []), image]);
  const shared = [...bySpot.entries()].filter(([, options]) => options.length > 1);
  const list = [...bySpot.entries()].map(
    ([spot, options]) => options.find((image) => image.id === choice[spot]) ?? options[0]
  );
  const types = TYPE_ORDER.filter((type) => list.some((image) => image.type === type));
  const picked = list.filter((image) => !skipped.includes(image.type));
  const creator = list[0]?.creator ?? "";
  // Spots that already have another standalone image saved
  const replacing = picked.filter((image) => {
    const saved = savedBySpot.get(imageSpot(image));
    return saved && saved.id !== image.id;
  });
  // The saved sets whose image is replaced, with the images. A saved standalone image already replaced its set's.
  const replacingSets = new Map<string, { set: SavedSetImage; images: StandaloneAsset[] }>();
  for (const image of picked) {
    const set = setImageBySpot.get(imageSpot(image));
    if (!set || savedBySpot.has(imageSpot(image))) continue;
    replacingSets.set(set.set_id, { set, images: [...(replacingSets.get(set.set_id)?.images ?? []), image] });
  }

  const handleDownload = async () => {
    setQueuing(true);
    const resp = await AddItemToDownloadQueue({
      media_item: mediaItem,
      poster_sets: [],
      source: "download_window",
      assets: picked.map((image) => ({ ...image, auto_download: autoDownload })),
    });
    setQueuing(false);
    if (resp.status === "error") {
      toast.error("Couldn't add the standalone images to the Download Queue", { description: resp.error?.message });
      return;
    }
    toast.success(
      `Added ${picked.length} standalone ${makePlural(picked.length, "image")} for '${mediaItem.title}' to the Download Queue`
    );
    onQueued(picked.map((image) => image.id));
    onClose();
  };

  return (
    <Dialog
      open={images !== null}
      onOpenChange={(open) => {
        if (!open && !queuing) onClose();
      }}
    >
      {/* The same window as a set's */}
      <DownloadWindow>
        <DownloadWindowHeader
          title={list.length === 1 ? `Standalone ${imageLabel(list[0])}` : "Standalone images"}
          creator={creator}
          view={view}
          onViewChange={setView}
          imageCount={picked.length}
        />

        <DownloadWindowBody
          view={view}
          preview={
            <DownloadPreview
              roomy={!phone}
              creator={creator}
              items={[
                {
                  key: "standalone",
                  title: mediaItem.title,
                  mediaItem,
                  images: list,
                  selected: types.filter((type) => !skipped.includes(type)),
                  waiting: [],
                  toggle: queuing ? undefined : toggleType,
                },
              ]}
            />
          }
        >
          <section className={cn(panelClass, "border-border bg-secondary/30")}>
            <div className="flex items-center gap-3">
              <div className="w-10 shrink-0 overflow-hidden rounded-md bg-secondary/40 shadow-md shadow-black/30 ring-1 ring-white/5">
                <AssetImage image={mediaItem} imageType="item" className="w-full" frame={false} />
              </div>
              <div className="flex min-w-0 flex-1 flex-col">
                <span className="line-clamp-2 font-semibold leading-snug [overflow-wrap:anywhere]">
                  {mediaItem.title}
                </span>
                <span className="truncate text-[13px] text-muted-foreground">
                  {[mediaItem.year, mediaItem.library_title].filter(Boolean).join(" · ")}
                </span>
              </div>
            </div>

            <div className="flex flex-col gap-2">
              <span className={sectionLabelClass}>Image types</span>
              <div className="flex flex-wrap gap-2">
                {types.map((type) => (
                  <TypeChip
                    key={type}
                    label={DOWNLOAD_IMAGE_TYPE_OPTIONS.find((opt) => opt.value === type)?.label ?? type}
                    checked={!skipped.includes(type)}
                    count={list.filter((image) => image.type === type).length}
                    disabled={queuing}
                    onClick={() => toggleType(type)}
                  />
                ))}
              </div>
              <p className="text-xs text-muted-foreground">
                {list.length === 1
                  ? "It's saved for its own spot, your sets keep the others."
                  : "Each one is saved for its own spot, your sets keep the others."}
              </p>
            </div>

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
                          imageAspect(image.type) === "poster" || imageAspect(image.type) === "square"
                            ? "w-20"
                            : "w-36",
                          isPicked ? "ring-2 ring-[var(--primary-dynamic)]" : "opacity-60 hover:opacity-100"
                        )}
                      >
                        <AssetImage
                          image={image}
                          imageType="mediux"
                          aspect={imageAspect(image.type)}
                          className="w-full"
                        />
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

            {[...replacingSets.values()].map(({ set, images: replaced }) => (
              <p key={set.set_id} className="flex items-start gap-1.5 text-xs text-amber-300">
                <Replace className="mt-px h-3.5 w-3.5 shrink-0" />
                <span>
                  Replaces the {replacedNames(replaced)} from your saved set by {set.creator} (
                  <a
                    href={mediuxSetURL(mediuxSiteLink, set.set_type, set.set_id)}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="underline"
                  >
                    Set {set.set_id}
                  </a>
                  ).
                </span>
              </p>
            ))}

            {replacing.length > 0 && (
              <p className="flex items-start gap-1.5 text-xs text-amber-300">
                <Replace className="mt-px h-3.5 w-3.5 shrink-0" />
                <span>
                  Replaces the saved standalone {makePlural(replacing.length, "image")} for{" "}
                  {replacing.map(imageLabel).join(", ")}.
                </span>
              </p>
            )}

            <SettingsGroup
              help={[
                {
                  label: "Auto Download",
                  description:
                    "Download again when the creator updates or replaces an image on MediUX, and when your media server changes the item",
                },
              ]}
            >
              <SettingPill
                label="Auto Download"
                checked={autoDownload}
                disabled={queuing}
                onCheckedChange={setAutoDownload}
              />
            </SettingsGroup>
          </section>
          {picked.length === 0 && <NothingPicked />}
        </DownloadWindowBody>

        <DialogFooter className={windowFooterClass}>
          {picked.length > 0 && (
            <DownloadWindowCount
              images={picked.length}
              size={picked.reduce((size, image) => size + (image.file_size || 0), 0)}
            />
          )}
          <div className="ml-auto flex shrink-0 gap-2">
            <DialogClose asChild>
              <Button variant="outline" className="cursor-pointer" disabled={queuing}>
                Cancel
              </Button>
            </DialogClose>
            <Button
              className="cursor-pointer"
              onClick={() => void handleDownload()}
              disabled={queuing || picked.length === 0}
            >
              {queuing ? <Loader className="h-4 w-4 animate-spin" /> : <Download className="h-4 w-4" />}
              {queuing ? "Adding..." : "Download"}
            </Button>
          </div>
        </DialogFooter>
      </DownloadWindow>
    </Dialog>
  );
}
