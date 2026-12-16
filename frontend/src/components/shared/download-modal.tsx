import type { CollectionItem } from "@/app/collections/page";
import { availableImageCount, isImageAvailable } from "@/helper/download-modal/image-availability";
import { allSavedWithSet } from "@/helper/download-modal/set-to-form-item";
import { formatDownloadProgressShortText, formatDownloadProgressText } from "@/helper/format-download-progress";
import { formatDownloadSize } from "@/helper/format-download-size";
import { formatImageTypeLabels } from "@/helper/format-image-type";
import { makePlural } from "@/helper/make_plural";
import { upsertSavedSets } from "@/helper/media-item-update-saved-sets";
import { mediuxSetURL, useMediuxSiteLink } from "@/helper/mediux-links";
import { AddNewItemToDB } from "@/services/database/add";
import type { DownloadResult } from "@/services/database/add";
import { GetSavedAssets } from "@/services/database/saved-assets";
import { AddItemToDownloadQueue } from "@/services/downloads/queue-add";
import { subscribeToDownloadQueue } from "@/services/downloads/queue-stream";
import { type DownloadWindowResult, SubmitDownloadWindow } from "@/services/downloads/window-submit";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  ArrowRightLeft,
  Check,
  ChevronDown,
  Clock,
  Database,
  DatabaseZap,
  Download,
  Info,
  Layers,
  Library,
  Loader,
  Minus,
  OctagonMinus,
  RefreshCcw,
  Replace,
  TriangleAlert,
  User,
  X,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { z } from "zod";

import { useEffect, useId, useMemo, useRef, useState } from "react";
import React from "react";
import type { ControllerRenderProps } from "react-hook-form";
import { useForm, useWatch } from "react-hook-form";
import { Link, useNavigate } from "react-router";

import { AssetImage } from "@/components/shared/asset-image";
import { DownloadPreview, type PreviewItem } from "@/components/shared/download-modal-preview";
import { DownloadProgressBar } from "@/components/shared/download-progress-bar";
import { FavoriteRankBadge } from "@/components/shared/favorite-rank-badge";
import { SegmentedControl } from "@/components/shared/filter-panel";
import { PopoverHelp } from "@/components/shared/popover-help";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/accordion";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogOverlay,
  DialogPortal,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Form, FormField } from "@/components/ui/form";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Lead } from "@/components/ui/typography";

import { cn } from "@/lib/cn";
import { log } from "@/lib/logger";
import { useMediaStore } from "@/lib/stores/global-store-media-store";
import { useSearchQueryStore } from "@/lib/stores/global-store-search-query";
import { downloadDefaultsFor, useUserPreferencesStore } from "@/lib/stores/global-user-preferences";

import { useMediaQuery } from "@/hooks/use-media-query";
import { useSavesOnly } from "@/hooks/use-saves-only";

import type { DBPosterSetDetail, DBSavedItem, PosterSet } from "@/types/database/db-poster-set";
import type { DownloadQueueProgress } from "@/types/database/download-queue";
import type { MediaItem, SelectedTypes } from "@/types/media-and-posters/media-item-and-library";
import type {
  BaseSetInfo,
  CollectionItemImageFile,
  ImageFile,
  NewCollection,
  SetSummary,
} from "@/types/media-and-posters/sets";
import { type SavedAsset, imageSpot } from "@/types/media-and-posters/standalone";
import {
  DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS,
  DOWNLOAD_IMAGE_TYPE_OPTIONS,
  TYPE_DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS,
  TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS,
} from "@/types/ui-options";

export interface FormItemDisplay {
  MediaItem: MediaItem;
  Set: PosterSet;
}

type SourceType = "show" | "movie" | "collection";

interface AssetTypeFormValues {
  types: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS[];
  autodownload?: boolean;
  autoupgrade?: boolean;
  addToDBOnly?: boolean;
  source?: SourceType;
}

export type TaskStatus = "pending" | "in-progress" | "completed" | "failed" | "skipped";

type AddToDBTaskPayload = {
  kind: "addToDB";
  itemKey: string;
  itemTitle: string;
  mediaItem: MediaItem;
  posterSet: DBPosterSetDetail;
  addToDBOnly: boolean;
  downloadResult?: DownloadResult; // The images downloaded for the set, for the statistics
};

// Downloads the item's images, or the collection's own images, in the Download Queue
type AddToQueueTaskPayload = {
  kind: "addToQueue";
  itemKey: string;
  itemTitle: string;
  dbItem: DBSavedItem;
  imageCount: number; // The images the job downloads, until the queue says
  formItem?: FormItemDisplay; // Marked as saved on the page when the job finishes
  jobId?: number; // The job in the Download Queue, once it's added
};

// Non-Retryable “record only” task (e.g. fetch latest media item failed)
type NoteTaskPayload = {
  kind: "note";
  itemKey: string;
  itemTitle: string;
};

type TaskPayload = AddToDBTaskPayload | AddToQueueTaskPayload | NoteTaskPayload;

type Task = {
  id: string;
  status: TaskStatus;
  label: string;
  attempts: number;
  payload: TaskPayload;
  error?: string;
};

type ItemProgress = {
  itemKey: string;
  title: string;
  tasks: Task[];
};

type DownloadProgress = {
  currentText: string;
  currentShortText?: string; // currentText for narrow screens
  totalPlanned: number;
  items: Record<string, ItemProgress>;
};

// helper for stable ids
const newId = () => globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random().toString(16).slice(2)}`;

// derive progress counts from tasks, with the images of the Download Queue jobs (uses totalPlanned so total doesn't grow as tasks are added)
const getOverallCounts = (state: DownloadProgress, jobProgress: Record<number, DownloadQueueProgress>) => {
  let done = 0;
  let total = 0;
  for (const task of Object.values(state.items).flatMap((i) => i.tasks || [])) {
    // Notes and skipped tasks shouldn't affect progress totals
    if (task.payload.kind === "note" || task.status === "skipped") continue;
    const finished = task.status === "completed" || task.status === "failed";
    if (task.payload.kind === "addToQueue") {
      const job = task.payload.jobId ? jobProgress[task.payload.jobId] : undefined;
      const images = job?.total || task.payload.imageCount || 1;
      total += images;
      done += finished ? images : (job?.done ?? 0);
    } else {
      total += 1;
      if (finished) done += 1;
    }
  }

  total = Math.max(total, state.totalPlanned);
  if (total === 0) return { done: 0, total: 1 };
  return { done: Math.min(done, total), total };
};

// derive progress (0..100) from tasks
const getOverallProgress = (state: DownloadProgress, jobProgress: Record<number, DownloadQueueProgress>) => {
  const { done, total } = getOverallCounts(state, jobProgress);
  return Math.round((done / total) * 100);
};

const getErrorsByItem = (state: DownloadProgress) =>
  Object.values(state.items)
    .map((i) => ({
      itemKey: i.itemKey,
      title: i.title,
      errors: i.tasks.filter((t) => t.status === "failed"),
    }))
    .filter((x) => x.errors.length > 0);

// Only Plex has square art
const SQUARE_ART_HELP =
  "Square art is applied on Plex only. Other media servers save it next to your media when Save Images Locally is on.";
const COLLECTION_SQUARE_ART_HELP = "Square art is applied on Plex only. Other media servers skip it.";
// Only Jellyfin and Emby have a thumb
const THUMB_HELP =
  "Thumbs are applied on Jellyfin and Emby only. Plex and Silo save them next to your media when Save Images Locally is on.";

// queuedImageCount is how many of the set's images a Download Queue job downloads for the item, like the queue counts them
const queuedImageCount = (images: ImageFile[], types: string[], mediaItem: MediaItem) =>
  images.filter((img) => {
    const seasons = mediaItem.series?.seasons ?? [];
    switch (img.type) {
      case "poster":
      case "backdrop":
      case "logo":
      case "square_art":
      case "thumb":
        return types.includes(img.type);
      case "season_poster":
      case "season_backdrop":
        return types.includes(img.type) && seasons.some((season) => season.season_number === img.season_number);
      case "titlecard":
        return (
          types.includes("titlecard") &&
          seasons.some(
            (season) =>
              season.season_number === img.season_number &&
              season.episodes.some((ep) => ep.episode_number === img.episode_number)
          )
        );
      default:
        return false;
    }
  }).length;

// Unique key for a media item in the form
// Some media servers (e.g. Silo) use the same rating key for an item in every library it is in,
// so the library title is part of the key, like it is for the media items in the database
const getItemFormKey = (mediaItem: MediaItem) =>
  `${mediaItem.rating_key}_${(mediaItem.library_title || "").replace(/[^a-zA-Z0-9]/g, "_")}`;

const formSchema = z
  .object({
    selectedOptionsByItem: z.record(
      z.string(),
      z.object({
        types: z.array(z.enum(DOWNLOAD_IMAGE_TYPE_OPTIONS.map((opt) => opt.value as TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS))),
        autodownload: z.boolean().optional(),
        autoupgrade: z.boolean().optional(),
        source: z.enum(["movie", "collection"]).optional(),
        addToDBOnly: z.boolean().optional(),
      })
    ),
    collectionTypes: z
      .array(z.enum(DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS.map((opt) => opt.value) as [string, ...string[]]))
      .optional(),
  })
  .refine(
    (data) =>
      Object.values(data.selectedOptionsByItem).some((item) => Array.isArray(item.types) && item.types.length > 0) ||
      (data.collectionTypes?.length ?? 0) > 0,
    {
      message: "Please select at least one image type to download.",
      path: ["selectedOptionsByItem.message"],
    }
  );

export interface DownloadModalProps {
  // collection_id is a collection set's TMDB collection, saved_collection_types its collection images that are saved
  baseSetInfo: BaseSetInfo & { collection_id?: string; saved_collection_types?: string[] };
  formItems: FormItemDisplay[];
  autoDownloadDefault?: boolean;
  onDownloadComplete?: (item: MediaItem) => void;
  // Libraries that share the same media server item (e.g. Silo), so the images apply to all of them
  sharedLibraryTitles?: string[];
  // A collection set's own poster and backdrop, the media server collection they apply to, the others they can apply to,
  // and the collection aura can create
  collectionImages?: {
    collection: CollectionItem;
    images: CollectionItemImageFile[];
    newCollection?: NewCollection;
    options?: CollectionItem[];
    // The library's movies each collection doesn't have, by rating key, added on download
    missingMovies?: Record<string, NewCollection["movies"]>;
  };
  // Called with the collection a download created
  onCollectionCreated?: (collection: CollectionItem) => void;
  // What opens the download window, the download icon when it isn't set
  trigger?: React.ReactNode;
  // A box set's window opens with the items already saved from the creator hidden
  hideSavedDefault?: boolean;
  // The creators ranked above the box set's creator, so a box set can hide the items already saved from them
  higherRankedCreators?: string[];
  // A box set's window opens with the items already saved from higher ranked creators hidden
  hideHigherRankedDefault?: boolean;
}

// The key of the collection images in the download progress
const COLLECTION_PROGRESS_KEY = "collection";

// The error of a job that was removed from the Download Queue before it finished
const STOPPED_ERROR = "Removed from the Download Queue before it finished";

interface DuplicateMap {
  [mediaItemKey: string]: {
    options: Array<{
      id: string;
      type: "movie" | "collection";
      image?: ImageFile;
    }>;
    selectedType?: "movie" | "collection" | "";
  };
}

const findDuplicateMediaItems = (items: FormItemDisplay[]): DuplicateMap => {
  return items.reduce((acc: DuplicateMap, item) => {
    if (!acc[getItemFormKey(item.MediaItem)]) {
      acc[getItemFormKey(item.MediaItem)] = {
        options: [
          {
            id: item.Set.id,
            type: item.Set.type as "movie" | "collection",
            image:
              item.Set.images.find((img) => img.type === "poster") ||
              item.Set.images.find((img) => img.type === "backdrop"),
          },
        ],
      };
    } else {
      acc[getItemFormKey(item.MediaItem)].options.push({
        id: item.Set.id,
        type: item.Set.type as "movie" | "collection",
        image:
          item.Set.images.find((img) => img.type === "poster") ||
          item.Set.images.find((img) => img.type === "backdrop"),
      });
    }
    return acc;
  }, {});
};

// The look of the window's panels, labels and chips
const panelClass = "flex flex-col gap-4 rounded-xl border p-4 transition-colors";
// The footer's note pills on a wide screen
const footerPillClass =
  "inline-flex h-7 items-center gap-1.5 rounded-full border border-border bg-secondary/40 px-2.5 text-xs text-muted-foreground transition-colors hover:text-foreground cursor-pointer";
// The pick for the collection aura creates
const NEW_COLLECTION_KEY = "new";
export const sectionLabelClass = "text-xs font-medium tracking-wider text-muted-foreground uppercase";
const statusChipClass =
  "inline-flex h-[22px] items-center gap-1 rounded-full px-2 text-xs font-medium whitespace-nowrap cursor-pointer";
export const typeChipClass = (checked: boolean, disabled: boolean) =>
  cn(
    "inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-[13px] font-medium transition-colors",
    checked
      ? "border-[var(--primary-dynamic)] bg-[var(--primary-dynamic)]/15 text-foreground"
      : "border-border text-muted-foreground hover:text-foreground",
    disabled ? "cursor-not-allowed opacity-40" : "cursor-pointer"
  );

// TypeChipIcon shows how a type's download went, or a check when it's selected
// How another saved set has a type: already downloaded there, both waiting on it, or this set has it and takes it
type OtherSetKind = "" | "shared" | "takes";

// otherSetKind is how the other saved set has the type, isFuture when this set has no image of it yet either
function otherSetKind(set: { image_types?: string[] }, assetType: string, isFuture: boolean): OtherSetKind {
  const otherWaits = !!set.image_types && !set.image_types.includes(assetType);
  return !otherWaits ? "" : isFuture ? "shared" : "takes";
}

// Each kind has its own icon and color, the same on the type chip and its line
const otherSetStyles: Record<OtherSetKind, { Icon: LucideIcon; color: string }> = {
  "": { Icon: TriangleAlert, color: "text-amber-300" },
  shared: { Icon: Clock, color: "text-sky-300" },
  takes: { Icon: ArrowRightLeft, color: "text-emerald-300" },
};

export function TypeChipIcon({ status, checked }: { status?: TaskStatus; checked: boolean }) {
  if (status === "completed") return <Check className="h-3.5 w-3.5 text-green-400" strokeWidth={3} />;
  if (status === "failed") return <X className="h-3.5 w-3.5 text-red-400" strokeWidth={3} />;
  if (status === "in-progress") return <Loader className="h-3.5 w-3.5 animate-spin" />;
  if (status === "skipped") return <Check className="h-3.5 w-3.5 text-amber-300" strokeWidth={3} />;
  if (checked) return <Check className="h-3.5 w-3.5 text-[var(--primary-dynamic)]" strokeWidth={3} />;
  return null;
}

// HelpIcon opens its help on a click or tap
function HelpIcon({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <PopoverHelp
      ariaLabel={`About ${label}`}
      className="w-64 text-xs leading-snug"
      trigger={
        <button
          type="button"
          aria-label={`About ${label}`}
          className="rounded-full p-1 text-muted-foreground transition-colors hover:text-foreground cursor-pointer"
        >
          <Info className="h-3.5 w-3.5" />
        </button>
      }
    >
      {children}
    </PopoverHelp>
  );
}

// SettingSwitch is a setting with a switch. Its description opens from a help icon when compact, and on phones.
function SettingSwitch({
  label,
  description,
  compact = false,
  checked,
  disabled = false,
  onCheckedChange,
}: {
  label: string;
  description: string;
  compact?: boolean;
  checked: boolean;
  disabled?: boolean;
  onCheckedChange: (checked: boolean) => void;
}) {
  const id = useId();
  const labelClass = disabled ? "cursor-not-allowed opacity-50" : "cursor-pointer";

  return (
    <div className="flex items-center justify-between gap-4">
      <span className="flex min-w-0 flex-col">
        <span className="flex items-center gap-1">
          <label htmlFor={id} className={cn("text-sm font-medium", labelClass)}>
            {label}
          </label>
          <span className={cn("flex", !compact && "sm:hidden")}>
            <HelpIcon label={label}>{description}</HelpIcon>
          </span>
        </span>
        {!compact && (
          <label htmlFor={id} className={cn("hidden text-xs text-muted-foreground sm:block", labelClass)}>
            {description}
          </label>
        )}
      </span>
      <Switch id={id} checked={checked} disabled={disabled} onCheckedChange={onCheckedChange} />
    </div>
  );
}

// A setting as a pill that turns on and off, like the type chips. count shows when only some items have it on.
function SettingPill({
  label,
  checked,
  disabled = false,
  count,
  className,
  onCheckedChange,
}: {
  label: string;
  checked: boolean;
  disabled?: boolean;
  count?: string;
  className?: string;
  onCheckedChange: (checked: boolean) => void;
}) {
  return (
    <button
      type="button"
      aria-pressed={checked}
      disabled={disabled}
      className={cn(
        typeChipClass(checked, disabled),
        count && "border-[var(--primary-dynamic)]/50 text-foreground",
        className
      )}
      onClick={() => onCheckedChange(!checked)}
    >
      {checked ? (
        <Check className="h-3.5 w-3.5 text-[var(--primary-dynamic)]" strokeWidth={3} />
      ) : count ? (
        <Minus className="h-3.5 w-3.5 text-[var(--primary-dynamic)]" strokeWidth={3} />
      ) : null}
      {label}
      {count && <span className="text-xs text-muted-foreground tabular-nums">{count}</span>}
    </button>
  );
}

// The Settings heading, with one help icon for every setting, and the pills under it
function SettingsGroup({
  help,
  children,
}: {
  help: { label: string; description: string }[];
  children: React.ReactNode;
}) {
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center gap-1">
        <span className={sectionLabelClass}>Settings</span>
        <HelpIcon label="Settings">
          <div className="flex flex-col gap-1.5">
            {help.map(({ label, description }) => (
              <span key={label}>
                <span className="font-medium text-foreground">{label}:</span> {description}
              </span>
            ))}
          </div>
        </HelpIcon>
      </div>
      <div className="flex flex-wrap gap-2">{children}</div>
    </div>
  );
}

const DownloadModal: React.FC<DownloadModalProps> = ({
  baseSetInfo,
  formItems: allFormItems,
  autoDownloadDefault = true, // Default to true if not provided
  onDownloadComplete,
  sharedLibraryTitles = [],
  collectionImages,
  onCollectionCreated,
  trigger,
  hideSavedDefault = false,
  higherRankedCreators = [],
  hideHigherRankedDefault = false,
}) => {
  const navigate = useNavigate();
  const mediuxSiteLink = useMediuxSiteLink();
  const [isMounted, setIsMounted] = useState(false);

  // A box set can hide the items already saved from the creator, so only what's about to download shows.
  // The saved items are kept from when the window opened, so they don't vanish as they download.
  const canHideSaved = baseSetInfo.type === "boxset";
  const [hideSaved, setHideSaved] = useState(false);
  // The saved standalone images, and the items that keep theirs instead of the set's images
  const [savedAssets, setSavedAssets] = useState<SavedAsset[]>([]);
  const [keepAssets, setKeepAssets] = useState<Record<string, boolean>>({});
  const [savedAtOpen, setSavedAtOpen] = useState<Set<string>>(new Set());
  const savedFromCreator = (item: FormItemDisplay) =>
    !!item.MediaItem.db_saved_sets?.some(
      (set) => set.id === item.Set.id || set.creator?.toLowerCase() === baseSetInfo.creator?.toLowerCase()
    );
  // It can also hide the items already saved from a creator ranked above this one
  const [hideHigherRanked, setHideHigherRanked] = useState(false);
  const [higherRankedAtOpen, setHigherRankedAtOpen] = useState<Set<string>>(new Set());
  const savedFromHigherRanked = (item: FormItemDisplay) =>
    !!item.MediaItem.db_saved_sets?.some((set) =>
      higherRankedCreators.some((name) => name.toLowerCase() === set.creator?.toLowerCase())
    );
  // The items shown and downloaded
  const formItems = useMemo(() => {
    if (!canHideSaved) return allFormItems;
    return allFormItems.filter((item) => {
      const key = getItemFormKey(item.MediaItem);
      return !(hideSaved && savedAtOpen.has(key)) && !(hideHigherRanked && higherRankedAtOpen.has(key));
    });
  }, [allFormItems, canHideSaved, hideSaved, savedAtOpen, hideHigherRanked, higherRankedAtOpen]);

  // True when formItems spans more than one library (e.g. the same title also downloading
  // to another library), so each item's card can be labeled with which library it belongs to.
  const showLibraryNames = new Set(formItems.map((item) => item.MediaItem.library_title)).size > 1;

  // On a wide screen the window shows what downloads beside the options
  const wide = useMediaQuery("(min-width: 1024px)");
  // On a phone the window is a sheet from the bottom
  const phone = useMediaQuery("(max-width: 639px)");
  // Several items are rows under one card for all of them, each opening to its own options
  const useRows = formItems.length > 1;
  // Below a wide screen, the options and what downloads are two views
  const [view, setView] = useState<"options" | "images">("options");
  // How far the sheet is dragged down by its handle
  const [dragY, setDragY] = useState<number | null>(null);
  const dragStartRef = useRef(0);
  const closeRef = useRef<HTMLButtonElement>(null);
  const [openRows, setOpenRows] = useState<Set<string>>(new Set());
  const toggleRow = (key: string) =>
    setOpenRows((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });

  // Download Progress
  const [progress, setProgress] = useState<DownloadProgress>({
    currentText: "",
    totalPlanned: 0,
    items: {},
  });

  // State - Modal Button Texts
  const [buttonTexts, setButtonTexts] = useState({
    cancel: "Cancel",
    download: "Download",
  });

  // State - Selected Types - Files Size and Download Size
  const [selectedSizes, setSelectedSizes] = useState({
    fileCount: 0,
    downloadSize: 0,
    poster: 0,
    backdrop: 0,
    logo: 0,
    square_art: 0,
    thumb: 0,
    season_poster: 0,
    season_backdrop: 0,
    titlecard: 0,
  });

  // State - Duplicate Media Items
  const [duplicates, setDuplicates] = useState<DuplicateMap>({});

  // The set, sent with collection images for the statistics
  const setSummary: SetSummary = {
    id: baseSetInfo.id,
    title: baseSetInfo.title,
    type: baseSetInfo.type,
    creator: baseSetInfo.creator,
  };

  // The window's jobs in the Download Queue, their progress, and the task each job is for
  const [jobProgress, setJobProgress] = useState<Record<number, DownloadQueueProgress>>({});
  const queueJobsRef = useRef<Record<number, AddToQueueTaskPayload & { taskId: string }>>({});
  // Jobs that finished before the window knew they were its own
  const finishedJobsRef = useRef<Record<number, { status: "completed" | "failed"; error?: string }>>({});
  const [waitingJobs, setWaitingJobs] = useState(0);
  const [followingQueue, setFollowingQueue] = useState(false);
  const [queuingDone, setQueuingDone] = useState(false);
  const defaultAddToDBOnly = useUserPreferencesStore((state) => state.defaultAddToDBOnly);
  // With Apply Images to Media Server off, the images are only saved next to your media
  const savesOnly = useSavesOnly();
  const autoUpgradeSets = useUserPreferencesStore((state) => state.autoUpgradeSets);
  const defaultAutoUpgrade = useUserPreferencesStore((state) => state.defaultAutoUpgrade);

  // State - Add New Collection Items
  const defaultAutoAddNewCollectionItems = useUserPreferencesStore((state) => state.defaultAutoAddNewCollectionItems);
  const [autoAddNewCollectionItems, setAutoAddNewCollectionItems] = useState(defaultAutoAddNewCollectionItems);

  // The collection the collection images apply to, picked from the ones they can apply to or the one aura creates
  const [pickedCollectionKey, setPickedCollectionKey] = useState<string | null>(null);
  const collectionChoices = useMemo(() => {
    if (!collectionImages) return [];
    const choices = [...(collectionImages.options ?? [])];
    const current = collectionImages.collection;
    if (current.rating_key && !choices.some((c) => c.rating_key === current.rating_key)) choices.unshift(current);
    return choices;
  }, [collectionImages]);
  const newCollection = collectionImages?.newCollection;
  const collectionKey =
    pickedCollectionKey ?? (collectionImages?.collection.rating_key || (newCollection ? NEW_COLLECTION_KEY : ""));
  const creatingCollection = collectionKey === NEW_COLLECTION_KEY && newCollection !== undefined;
  const targetCollection: CollectionItem | undefined = !collectionImages
    ? undefined
    : creatingCollection && newCollection
      ? {
          // The collection aura creates on download, it has no key yet
          rating_key: "",
          index: "",
          title: newCollection.title,
          child_count: newCollection.movies.length,
          media_items: [],
          library_title: newCollection.library_title,
        }
      : (collectionChoices.find((c) => c.rating_key === collectionKey) ?? collectionImages.collection);

  // User Preferences
  const downloadDefaults = useUserPreferencesStore((state) => state.downloadDefaults);
  const libraryDownloadDefaults = useUserPreferencesStore((state) => state.libraryDownloadDefaults);

  // The collection image types this set has, checked to start when they're in the Download Defaults
  const collectionImageTypes = DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS.map((opt) => opt.value).filter((type) =>
    collectionImages?.images.some((img) => img.type === type)
  );
  const defaultCollectionTypes = collectionImageTypes.filter((type) => downloadDefaults.includes(type));

  // Media Store
  const { setMediaItem } = useMediaStore();

  // Search Query Store
  const { setSearchQuery } = useSearchQueryStore();

  // Cancel Ref
  const cancelRef = useRef(false);

  // Function - Reset Progress Values
  const resetProgress = () => {
    setProgress({
      currentText: "",
      totalPlanned: 0,
      items: {},
    });
  };

  // Function - Close Modal
  const handleClose = () => {
    cancelRef.current = true;
    setIsMounted(false);
    resetProgress();
    // The jobs keep going in the Download Queue
    queueJobsRef.current = {};
    setJobProgress({});
    setWaitingJobs(0);
    setFollowingQueue(false);
    setQueuingDone(false);
    setButtonTexts({
      cancel: "Cancel",
      download: "Download",
    });
    form.reset();
    setOpenRows(new Set());
    setView("options");
  };

  // Function - Handle Link Click
  const getMediuxBaseUrl = () => mediuxSetURL(mediuxSiteLink, baseSetInfo.type, baseSetInfo.id);

  // The image types the set has images for that can be downloaded for the item now
  const computeAssetTypes = (item: FormItemDisplay): TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS[] => {
    if (!item.Set) return [];
    const types = DOWNLOAD_IMAGE_TYPE_OPTIONS.map((option) => option.value);
    return types.filter((type) => availableImageCount(item.Set.images, type, item.MediaItem) > 0);
  };

  const getPossibleFutureAssetTypes = (item: FormItemDisplay): TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS[] => {
    const supportedTypes: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS[] =
      item.Set.type === "show"
        ? DOWNLOAD_IMAGE_TYPE_OPTIONS.map((option) => option.value)
        : ["poster", "backdrop", "logo", "square_art", "thumb"];

    const existingTypes = new Set(computeAssetTypes(item));
    return supportedTypes.filter((type) => !existingTypes.has(type));
  };

  // The selections the window opens with, from the download defaults
  const defaultFormValues = (): z.infer<typeof formSchema> => ({
    selectedOptionsByItem: allFormItems.reduce(
      (acc, item) => {
        acc[getItemFormKey(item.MediaItem)] = {
          types: [
            ...computeAssetTypes(item),
            // Possible future types too, unless another saved set already downloads them
            ...getPossibleFutureAssetTypes(item).filter(
              (type) => !item.MediaItem?.db_saved_sets?.some((s) => s.id !== item.Set.id && s.selected_types?.[type])
            ),
          ].filter((type) =>
            downloadDefaultsFor({ downloadDefaults, libraryDownloadDefaults }, item.MediaItem.library_title).includes(
              type
            )
          ),
          autodownload: autoDownloadDefault,
          autoupgrade: defaultAutoUpgrade,
          addToDBOnly: defaultAddToDBOnly,
          source: item.Set.type === "movie" || item.Set.type === "collection" ? item.Set.type : undefined,
        };
        return acc;
      },
      {} as z.infer<typeof formSchema>["selectedOptionsByItem"]
    ),
    collectionTypes: defaultCollectionTypes,
  });

  // Define Form
  const form = useForm<z.infer<typeof formSchema>>({
    resolver: zodResolver(formSchema),
    mode: "onChange",
    defaultValues: defaultFormValues(),
  });

  const watchSelectedOptions = useWatch({
    control: form.control,
    name: "selectedOptionsByItem",
  });
  const watchCollectionTypes = useWatch({
    control: form.control,
    name: "collectionTypes",
  });

  useEffect(() => {
    // If all the form items are set to "Add to Database Only", change button text
    let download = "Add to Database";
    if (!Object.values(watchSelectedOptions).every((option) => option.addToDBOnly || option.types?.length === 0)) {
      // The items to download are all saved with this set
      const downloading = allFormItems.filter((item) => {
        const option = watchSelectedOptions[getItemFormKey(item.MediaItem)];
        return option && !option.addToDBOnly && (option.types?.length ?? 0) > 0;
      });
      download = allSavedWithSet(downloading) ? "Redownload" : "Download";
    }
    setButtonTexts((prev) => (prev.download === download ? prev : { ...prev, download }));
    // Only when the selections change, so a download that marks the items saved keeps its text
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [watchSelectedOptions]);

  // The window's items, which stay the same when a download marks an item saved
  const formItemsKey = allFormItems
    .map((item) => `${getItemFormKey(item.MediaItem)}:${item.Set.type}:${item.Set.id}`)
    .join("|");

  useEffect(() => {
    const dups = findDuplicateMediaItems(allFormItems);
    setDuplicates(
      Object.fromEntries(
        Object.entries(dups)
          .filter(([, value]) => value.options.length > 1)
          .map(([key, value]) => {
            // Set initial selection to "movie" if available
            const hasMovie = value.options.some((opt) => opt.type === "movie");
            return [
              key,
              {
                ...value,
                selectedType: hasMovie ? "movie" : "collection",
              },
            ];
          })
      )
    );

    // Update form values for duplicates
    Object.entries(dups)
      .filter(([, value]) => value.options.length > 1)
      .forEach(([key, value]) => {
        const hasMovie = value.options.some((opt) => opt.type === "movie");

        // Uncheck collection if movie is available
        if (hasMovie) {
          form.setValue(`selectedOptionsByItem.${key}`, {
            ...form.getValues(`selectedOptionsByItem.${key}`),
            source: "movie",
          });
        }
      });
    // formItems is rebuilt when an item is saved, formItemsKey only changes when the items do
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [formItemsKey, form]);

  useEffect(() => {
    const calculateSizes = () => {
      let totalFiles = 0;
      let totalSize = 0;
      const titleImages = { poster: 0, backdrop: 0, logo: 0, square_art: 0, thumb: 0 };
      const seasonImages = { season_poster: 0, season_backdrop: 0 };
      let numOfTitlecards = 0;

      // Iterate through each selected item
      Object.entries(watchSelectedOptions).forEach(([itemKey, selection]) => {
        // Find the corresponding form item to access PosterFile sizes
        const formItem = formItems.find((item) => getItemFormKey(item.MediaItem) === itemKey);

        if (!formItem || !selection.types || selection.addToDBOnly) return;

        // Count files and sum sizes for each selected type
        selection.types.forEach((type) => {
          switch (type) {
            case "poster":
            case "backdrop":
            case "logo":
            case "square_art":
            case "thumb": {
              const image = formItem.Set.images.find((img) => img.type === type && img.file_size);
              if (image && image.file_size) {
                totalSize += image.file_size;
                totalFiles += 1;
                titleImages[type] += 1;
              }
              break;
            }
            case "season_poster":
            case "season_backdrop":
              // Specials are season 0
              formItem.Set.images.forEach((sp) => {
                if (sp.type !== type || !sp.file_size) return;
                const seasons = formItem.MediaItem.series?.seasons;
                if (seasons && !seasons.some((season) => season.season_number === sp.season_number)) return;
                totalSize += sp.file_size;
                totalFiles += 1;
                seasonImages[type] += 1;
              });
              break;
            case "titlecard":
              formItem.Set.images.forEach((tc) => {
                if (tc.type === "titlecard" && tc.file_size) {
                  if (formItem.MediaItem.series && formItem.MediaItem.series.seasons) {
                    // Check if episode exists in MediaItem
                    const episodeExists = formItem.MediaItem.series.seasons.some((season) =>
                      season.episodes.some(
                        (ep) => ep.season_number === tc.season_number && ep.episode_number === tc.episode_number
                      )
                    );
                    if (episodeExists) {
                      totalSize += tc.file_size;
                      totalFiles += 1;
                      numOfTitlecards += 1;
                    }
                  } else {
                    totalSize += tc.file_size;
                    totalFiles += 1;
                    numOfTitlecards += 1;
                  }
                }
              });
              break;
          }
        });
      });

      setSelectedSizes({
        fileCount: totalFiles,
        downloadSize: totalSize,
        ...titleImages,
        ...seasonImages,
        titlecard: numOfTitlecards,
      });
    };

    calculateSizes();
  }, [formItems, watchSelectedOptions]);

  const LOG_VALUES = () => {
    log("INFO", "Download Modal", "Debug Info", "Logging props values:", {
      baseSetInfo,
      autoDownloadDefault,
    });
    log("INFO", "Download Modal", "Debug Info", "Logging form items:", formItems);
    log("INFO", "Download Modal", "Debug Info", "Logging form values:", form);
    log("INFO", "Download Modal", "Debug Info", "Logging watch selected types:", watchSelectedOptions);
    log("INFO", "Download Modal", "Debug Info", "Logging progress:", progress);
    log("INFO", "Download Modal", "Debug Info", "Logging duplicates:", duplicates);
  };

  // --- Progress/Task Helpers ---
  const setCurrentText = (text: string, shortText?: string) => {
    setProgress((prev) => ({
      ...prev,
      currentText: text,
      currentShortText: shortText,
    }));
  };

  const upsertItem = (itemKey: string, title: string) => {
    setProgress((prev) => {
      if (prev.items[itemKey]) return prev;
      return {
        ...prev,
        items: {
          ...prev.items,
          [itemKey]: { itemKey, title, tasks: [] },
        },
      };
    });
  };

  const addTask = (itemKey: string, title: string, task: Task) => {
    setProgress((prev) => {
      const existing = prev.items[itemKey] ?? { itemKey, title, tasks: [] as Task[] };
      return {
        ...prev,
        items: {
          ...prev.items,
          [itemKey]: {
            ...existing,
            title: existing.title || title,
            tasks: [...existing.tasks, task],
          },
        },
      };
    });
  };

  const updateTask = (taskId: string, updater: (t: Task) => Task) => {
    setProgress((prev) => {
      let changed = false;
      const nextItems: Record<string, ItemProgress> = {};

      for (const [itemKey, item] of Object.entries(prev.items)) {
        const idx = item.tasks.findIndex((t) => t.id === taskId);
        if (idx === -1) {
          nextItems[itemKey] = item;
          continue;
        }

        const nextTasks = [...item.tasks];
        nextTasks[idx] = updater(nextTasks[idx]);
        nextItems[itemKey] = { ...item, tasks: nextTasks };
        changed = true;
      }

      return changed ? { ...prev, items: nextItems } : prev;
    });
  };

  const findTask = (state: DownloadProgress, taskId: string): Task | undefined => {
    for (const item of Object.values(state.items)) {
      const t = item.tasks.find((x) => x.id === taskId);
      if (t) return t;
    }
    return undefined;
  };

  const getAssetStatus = (itemKey: string, assetType: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS): TaskStatus | undefined => {
    const tasks = progress.items[itemKey]?.tasks ?? [];
    const relevant = tasks.filter(
      (t) => t.payload.kind === "addToQueue" && t.payload.dbItem.poster_sets[0]?.selected_types?.[assetType]
    );
    if (relevant.length === 0) return undefined;

    // Aggregate status so multi-file types don't "lose" completion due to a final skipped task.
    if (relevant.some((t) => t.status === "failed")) return "failed";
    if (relevant.some((t) => t.status === "in-progress")) return "in-progress";
    if (relevant.some((t) => t.status === "pending")) return "pending";
    if (relevant.some((t) => t.status === "completed")) return "completed";
    return "skipped"; // all skipped
  };

  // Mark the item as saved on the page
  const markItemSaved = (latestMediaItem: MediaItem, item: FormItemDisplay, selectedTypes: SelectedTypes) => {
    const imageTypes = [
      ...new Set(
        (item.Set.images ?? [])
          .filter((image) => isImageAvailable(image, image.type as TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS, latestMediaItem))
          .map((image) => image.type)
      ),
    ];
    onDownloadComplete?.(upsertSavedSets(latestMediaItem, item.Set.id, item.Set.creator, selectedTypes, imageTypes));
  };

  const runAddToDBTask = async (taskId: string, payload: AddToDBTaskPayload): Promise<boolean> => {
    updateTask(taskId, (t) => ({
      ...t,
      status: "in-progress",
      attempts: (t.attempts ?? 0) + 1,
      error: undefined,
    }));
    setCurrentText(`Adding "${payload.itemTitle}" to DB`, "Adding to DB");

    try {
      const resp = await AddNewItemToDB(
        payload.mediaItem,
        payload.posterSet,
        payload.addToDBOnly,
        autoAddNewCollectionItems,
        payload.downloadResult
      );
      if (resp.status === "error") {
        throw new Error(resp.error?.message || (typeof resp.error === "string" ? resp.error : "Unknown error"));
      }
      updateTask(taskId, (t) => ({ ...t, status: "completed" }));
      return true;
    } catch (error) {
      updateTask(taskId, (t) => ({
        ...t,
        status: "failed",
        error: `"${payload.itemTitle}" - Add to DB failed - ${error instanceof Error ? error.message : "Unknown error"}`,
      }));
      return false;
    }
  };

  const runAddToQueueTask = async (taskId: string, payload: AddToQueueTaskPayload): Promise<boolean> => {
    updateTask(taskId, (t) => ({
      ...t,
      status: "in-progress",
      attempts: (t.attempts ?? 0) + 1,
      error: undefined,
    }));
    setCurrentText(`Adding "${payload.itemTitle}" to the Download Queue`, "Adding to the queue");

    try {
      const resp = await AddItemToDownloadQueue(payload.dbItem);
      if (resp.status === "error" || !resp.data?.job_id) {
        throw new Error(resp.error?.message || (typeof resp.error === "string" ? resp.error : "Unknown error"));
      }
      followQueueJob(taskId, { ...payload, jobId: resp.data.job_id });
      return true;
    } catch (error) {
      updateTask(taskId, (t) => ({
        ...t,
        status: "failed",
        error: `"${payload.itemTitle}" - Add to queue failed - ${error instanceof Error ? error.message : "Unknown error"}`,
      }));
      return false;
    }
  };

  const retryTask = async (taskId: string) => {
    const t = findTask(progress, taskId);
    if (!t) return;

    // NOTE: "note" tasks are not retryable
    if (t.payload.kind === "note") return;

    if (t.payload.kind === "addToDB") {
      await runAddToDBTask(taskId, t.payload);
    } else if (t.payload.kind === "addToQueue") {
      setFollowingQueue(true);
      setQueuingDone(true);
      await runAddToQueueTask(taskId, t.payload);
    }

    setButtonTexts((prev) => ({ ...prev, download: "Download Again" }));
  };

  // followQueueJob follows a job the window added. It stays in progress until the job finishes in the Download Queue.
  // A job can finish before the window knows its ID, then it's finished straight away.
  const followQueueJob = (taskId: string, payload: AddToQueueTaskPayload & { jobId: number }) => {
    queueJobsRef.current[payload.jobId] = { ...payload, taskId };
    setWaitingJobs((n) => n + 1);
    updateTask(taskId, (t) => ({ ...t, payload }));
    const finished = finishedJobsRef.current[payload.jobId];
    if (finished) {
      delete finishedJobsRef.current[payload.jobId];
      finishQueueJob(payload.jobId, finished.status, finished.error);
    }
  };

  // finishQueueJob records how the window's job ended in the Download Queue
  const finishQueueJob = (jobId: number, status: "completed" | "failed", error?: string) => {
    const job = queueJobsRef.current[jobId];
    if (!job) {
      // Kept in case it's one of the window's jobs that finished before the window knew its ID
      finishedJobsRef.current[jobId] = { status, error };
      return;
    }
    delete queueJobsRef.current[jobId];
    updateTask(job.taskId, (t) => ({ ...t, status, error }));
    // The set is saved when its job finishes, unless the job was stopped
    if (job.formItem && error !== STOPPED_ERROR) {
      markItemSaved(job.dbItem.media_item, job.formItem, job.dbItem.poster_sets[0].selected_types);
    }
    setWaitingJobs((n) => Math.max(0, n - 1));
  };

  // Follows the window's jobs in the Download Queue while it's open
  useEffect(() => {
    if (!followingQueue) return;
    return subscribeToDownloadQueue({
      onSnapshot: (jobIds) => {
        // A job that isn't in the queue anymore already finished
        const inQueue = new Set(jobIds);
        for (const jobId of Object.keys(queueJobsRef.current).map(Number)) {
          if (!inQueue.has(jobId)) finishQueueJob(jobId, "completed");
        }
      },
      onJobStarted: (job) => {
        if (queueJobsRef.current[job.id]) setCurrentText(`Downloading ${job.media_item_title}`, "Downloading");
      },
      onJobProgress: (jobProgressUpdate) => {
        if (!queueJobsRef.current[jobProgressUpdate.job_id]) return;
        setJobProgress((prev) => ({ ...prev, [jobProgressUpdate.job_id]: jobProgressUpdate }));
        const image = jobProgressUpdate.active[0];
        if (image) {
          setCurrentText(
            formatDownloadProgressText(
              image,
              jobProgressUpdate.media_item_title,
              Math.min(jobProgressUpdate.done + 1, jobProgressUpdate.total),
              jobProgressUpdate.total
            ),
            formatDownloadProgressShortText(image)
          );
        }
      },
      onJobFinished: (job) => {
        const errors = job.result_errors?.length ? job.result_errors.join("\n") : undefined;
        finishQueueJob(job.id, job.status === "error" ? "failed" : "completed", errors);
      },
      onJobRemoved: (job) => finishQueueJob(job.id, "failed", STOPPED_ERROR),
      onQueueCleared: () => {
        for (const jobId of Object.keys(queueJobsRef.current).map(Number))
          finishQueueJob(jobId, "failed", STOPPED_ERROR);
      },
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [followingQueue]);

  // Done once every job the window added has finished
  useEffect(() => {
    if (!queuingDone || waitingJobs > 0) return;
    setQueuingDone(false);
    setFollowingQueue(false);
    setCurrentText("Completed!");
    setButtonTexts({ cancel: "Close", download: "Download Again" });
    setIsMounted(false);
  }, [queuingDone, waitingJobs]);

  type ItemOptions = z.infer<typeof formSchema>["selectedOptionsByItem"][string];

  // Whether the item is picked in the box set's other set, so its options here are off
  const itemDisabled = (item: FormItemDisplay) => {
    const isDuplicate = duplicates[getItemFormKey(item.MediaItem)];
    return Boolean(isDuplicate && isDuplicate.selectedType && isDuplicate.selectedType !== item.Set.type);
  };

  // The item's options with new types. Picking a type picks this set for an item in both of a box set's sets.
  const withTypes = (
    item: FormItemDisplay,
    value: AssetTypeFormValues | undefined,
    newTypes: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS[],
    checked: boolean
  ): ItemOptions => {
    const key = getItemFormKey(item.MediaItem);
    if (duplicates[key]) {
      const selectedType = checked ? (item.Set.type as "movie" | "collection") : "";
      setDuplicates((prev) => ({ ...prev, [key]: { ...prev[key], selectedType } }));
    }
    return {
      ...(value ?? {}),
      types: newTypes,
      autodownload: newTypes.length === 0 ? false : value?.autodownload,
      addToDBOnly: newTypes.length === 0 ? false : value?.addToDBOnly,
      source: item.Set.type === "movie" || item.Set.type === "collection" ? item.Set.type : undefined,
    };
  };

  // Sets an item's options from outside its own card
  const setItemOptions = (item: FormItemDisplay, value: ItemOptions) =>
    form.setValue(`selectedOptionsByItem.${getItemFormKey(item.MediaItem)}`, value, {
      shouldDirty: true,
      shouldValidate: true,
    });

  const renderFormItemAssetType = (
    field: ControllerRenderProps<
      { selectedOptionsByItem: Record<string, AssetTypeFormValues> },
      `selectedOptionsByItem.${string}`
    >,
    assetType: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS,
    item: FormItemDisplay
  ) => {
    const types = field.value?.types || [];
    const isDuplicate = duplicates[getItemFormKey(item.MediaItem)];

    // Calculate checked state
    const isChecked = types.includes(assetType) && (!isDuplicate || isDuplicate.selectedType === item.Set.type);

    // Calculate disabled state
    const isDisabled = Boolean(isDuplicate && isDuplicate.selectedType && isDuplicate.selectedType !== item.Set.type);

    // Check download status from task state
    const status = getAssetStatus(getItemFormKey(item.MediaItem), assetType);
    const isLoading = status === "in-progress";

    // Check if *this assetType* is already downloaded in another set (using DBSavedSets)
    const downloadedSetForType = item.MediaItem?.db_saved_sets?.find(
      (set) => set.id !== item.Set.id && set.selected_types?.[assetType]
    );
    const otherSet = downloadedSetForType
      ? otherSetStyles[
          otherSetKind(downloadedSetForType, assetType, getPossibleFutureAssetTypes(item).includes(assetType))
        ]
      : undefined;

    // Only the images that can be downloaded now, none for a possible future type
    const numberOfAssetType = availableImageCount(item.Set.images, assetType, item.MediaItem);

    const label = `${DOWNLOAD_IMAGE_TYPE_OPTIONS.find((opt) => opt.value === assetType)?.label}${numberOfAssetType > 1 ? "s" : ""}`;

    return (
      <button
        key={`${field.name}-${assetType}`}
        type="button"
        aria-pressed={isChecked}
        disabled={isDisabled}
        title={assetType === "square_art" ? SQUARE_ART_HELP : assetType === "thumb" ? THUMB_HELP : undefined}
        className={cn(typeChipClass(isChecked, isDisabled), isLoading && "animate-pulse")}
        onClick={() => {
          const checked = !isChecked;
          const newTypes = checked ? [...types, assetType] : types.filter((type: string) => type !== assetType);
          field.onChange(withTypes(item, field.value, newTypes, checked));
        }}
      >
        <TypeChipIcon status={status} checked={isChecked} />
        {label}
        {numberOfAssetType > 1 && (
          <span className="text-xs text-muted-foreground tabular-nums">{numberOfAssetType}</span>
        )}
        {otherSet && !status && <otherSet.Icon className={cn("h-3.5 w-3.5", otherSet.color)} />}
      </button>
    );
  };

  // The collection's own poster and backdrop, applied to the media server collection and not saved
  const renderCollectionImages = (collection: CollectionItem, created?: NewCollection) => {
    const createdHelp = created
      ? `Your media server doesn't have this collection. aura creates it with ${created.movies.length} ${makePlural(
          created.movies.length,
          "movie"
        )} (${created.movies.map((movie) => movie.title).join(", ")}) when you download a collection image, and adds the collection's new movies to it as they arrive.`
      : "";
    const collectionImagesHelp =
      "Applied to the collection on your media server when the Download Queue gets to them, then saved, so Auto Download keeps them up to date. Saved collections are on the Saved Items page.";
    const savedCollectionTypes = baseSetInfo.saved_collection_types ?? [];
    const missingMovies = collectionImages?.missingMovies?.[collection.rating_key] ?? [];
    const tasks = progress.items[COLLECTION_PROGRESS_KEY]?.tasks ?? [];
    const statusOf = (type: TYPE_DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS) =>
      tasks.find(
        (t) =>
          t.payload.kind === "addToQueue" && t.payload.dbItem.collection_images?.images.some((img) => img.type === type)
      )?.status;

    return (
      <FormField
        key={COLLECTION_PROGRESS_KEY}
        control={form.control}
        name="collectionTypes"
        render={({ field }) => (
          <section
            className={cn(
              panelClass,
              tasks.some((t) => t.status === "failed")
                ? "border-red-500/40 bg-red-500/5"
                : tasks.length > 0 && tasks.every((t) => t.status === "completed")
                  ? "border-green-500/40 bg-green-500/5"
                  : "border-border bg-secondary/30"
            )}
          >
            <div className="flex flex-col">
              <span className="flex flex-wrap items-center gap-1.5">
                <span className="font-semibold [overflow-wrap:anywhere]">{collection.title}</span>
                {/* The collection images saved from this set */}
                {savedCollectionTypes.length > 0 && (
                  <span className={cn(statusChipClass, "bg-green-500/15 text-green-400")}>
                    <Database className="h-3 w-3" />
                    Saved
                  </span>
                )}
              </span>
              <span className="flex items-center gap-1 text-[13px] text-muted-foreground">
                {created ? `New collection in ${created.library_title}` : "Collection"}
                {/* The full explanation opens from an icon */}
                <span className="flex">
                  <HelpIcon label={collection.title}>
                    <span className="flex flex-col gap-2">
                      {createdHelp}
                      {collectionImagesHelp}
                    </span>
                  </HelpIcon>
                </span>
              </span>
            </div>
            {created && (
              <p className="text-xs text-muted-foreground">
                Created with {created.movies.length} {makePlural(created.movies.length, "movie")} when you download a
                collection image.
              </p>
            )}
            {/* The collections the images can apply to, when there's more than one */}
            {collectionChoices.length + (newCollection ? 1 : 0) > 1 && (
              <div className="flex flex-col gap-2">
                <span className={sectionLabelClass}>Apply to</span>
                <Select value={collectionKey} onValueChange={setPickedCollectionKey} disabled={isMounted}>
                  <SelectTrigger aria-label="Apply to" className="h-9 w-full cursor-pointer">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {newCollection && (
                      <SelectItem value={NEW_COLLECTION_KEY}>
                        Create {newCollection.title}
                        <span className="text-xs text-muted-foreground">
                          {newCollection.movies.length} {makePlural(newCollection.movies.length, "movie")}
                        </span>
                      </SelectItem>
                    )}
                    {collectionChoices.map((choice) => (
                      <SelectItem key={choice.rating_key} value={choice.rating_key}>
                        {choice.title}
                        <span className="text-xs text-muted-foreground">
                          {[choice.library_title, `${choice.child_count} ${makePlural(choice.child_count, "movie")}`]
                            .filter(Boolean)
                            .join(" · ")}
                        </span>
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            )}
            <div className="flex flex-col gap-2">
              <span className={sectionLabelClass}>Collection images</span>
              <div className="flex flex-wrap gap-2">
                {collectionImageTypes.map((type) => {
                  const status = statusOf(type);
                  const checked = field.value?.includes(type) ?? false;
                  return (
                    <button
                      key={type}
                      type="button"
                      aria-pressed={checked}
                      title={type === "collection_square_art" ? COLLECTION_SQUARE_ART_HELP : undefined}
                      className={cn(typeChipClass(checked, false), status === "in-progress" && "animate-pulse")}
                      onClick={() =>
                        field.onChange(
                          !checked ? [...(field.value ?? []), type] : (field.value ?? []).filter((t) => t !== type)
                        )
                      }
                    >
                      <TypeChipIcon status={status} checked={checked} />
                      {DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS.find((opt) => opt.value === type)?.label}
                      {savedCollectionTypes.includes(type) && <span className="text-xs text-green-400">Saved</span>}
                    </button>
                  );
                })}
              </div>
            </div>
            {/* The movies a collection you have gets when the images are downloaded */}
            {!created && missingMovies.length > 0 && (
              <p className="text-xs text-muted-foreground">
                {missingMovies.map((movie) => (movie.year ? `${movie.title} (${movie.year})` : movie.title)).join(", ")}{" "}
                {missingMovies.length === 1 ? "is" : "are"} added to {collection.title} when you download a collection
                image.
              </p>
            )}
          </section>
        )}
      />
    );
  };

  const optionsOf = (item: FormItemDisplay) => watchSelectedOptions?.[getItemFormKey(item.MediaItem)];
  const typeLabel = (type: string) => DOWNLOAD_IMAGE_TYPE_OPTIONS.find((opt) => opt.value === type)?.label ?? type;

  // The items the All card sets, once each, leaving out the ones picked in a box set's other set
  const allCardItems = (): FormItemDisplay[] => {
    const byKey = new Map<string, FormItemDisplay>();
    for (const item of formItems) {
      const key = getItemFormKey(item.MediaItem);
      if (!itemDisabled(item) && !byKey.has(key)) byKey.set(key, item);
    }
    return [...byKey.values()];
  };

  // Each type and switch of the All card: the items it's for, how many have it on, and which way most of them are
  const allSettings = () => {
    const items = allCardItems();
    const types = DOWNLOAD_IMAGE_TYPE_OPTIONS.flatMap(({ value: type }) => {
      const holders = items.filter(
        (item) => computeAssetTypes(item).includes(type) || getPossibleFutureAssetTypes(item).includes(type)
      );
      if (holders.length === 0) return [];
      const isOn = (item: FormItemDisplay) => optionsOf(item)?.types?.includes(type) ?? false;
      const on = holders.filter(isOn).length;
      const future = holders.every((item) => getPossibleFutureAssetTypes(item).includes(type));
      return [{ type, future, holders, on, majority: on * 2 >= holders.length, isOn }];
    });
    // The switches are only for the items with types picked
    const picked = items.filter((item) => (optionsOf(item)?.types?.length ?? 0) > 0);
    const switches = (["addToDBOnly", "autodownload", "autoupgrade"] as const)
      .filter((name) => name !== "autoupgrade" || autoUpgradeSets)
      .map((name) => {
        const isOn = (item: FormItemDisplay) =>
          name === "autoupgrade" ? optionsOf(item)?.autoupgrade !== false : !!optionsOf(item)?.[name];
        const on = picked.filter(isOn).length;
        return { name, holders: picked, on, majority: on * 2 >= picked.length, isOn };
      });
    return { items, types, switches };
  };

  // Whether another saved set downloads the type for the item, so it starts off here
  const takenElsewhere = (item: FormItemDisplay, type: string) =>
    !!item.MediaItem.db_saved_sets?.some(
      (set) => set.id !== item.Set.id && set.selected_types?.[type as TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS]
    );

  // Whether the item's options differ from most of the other items, leaving out types another saved set has
  const isCustom = (item: FormItemDisplay, settings: ReturnType<typeof allSettings>) =>
    [...settings.types.filter((setting) => !takenElsewhere(item, setting.type)), ...settings.switches].some(
      (setting) =>
        setting.on > 0 &&
        setting.on < setting.holders.length &&
        setting.holders.includes(item) &&
        setting.isOn(item) !== setting.majority
    );

  // Sets the item's options to what most of the other items have
  const matchOthers = (item: FormItemDisplay, settings: ReturnType<typeof allSettings>) => {
    const value = optionsOf(item);
    const newTypes = settings.types
      .filter((setting) =>
        setting.holders.includes(item) && !takenElsewhere(item, setting.type) ? setting.majority : setting.isOn(item)
      )
      .map((setting) => setting.type);
    const next = withTypes(item, value, newTypes, newTypes.length > 0);
    if (newTypes.length > 0) {
      for (const setting of settings.switches) next[setting.name] = setting.majority;
    }
    setItemOptions(item, next);
  };

  // What the items are called on the All card
  const itemsNoun = (items: FormItemDisplay[]) =>
    items.every((item) => item.MediaItem.type === "movie")
      ? "movies"
      : items.every((item) => item.MediaItem.type === "show")
        ? "shows"
        : "items";

  const switchText = {
    addToDBOnly: { label: "Add to Database Only", description: "Save the sets without downloading any images now" },
    autodownload: {
      label: "Auto Download",
      description: "Check these sets for new images and image updates on your Auto Download schedule",
    },
    autoupgrade: {
      label: "Auto Upgrade",
      description: "Replace these sets with a favorite creator's set when there is one",
    },
  };

  // The card that sets every item's types and switches at once
  const renderAllItemsCard = (settings: ReturnType<typeof allSettings>) => {
    if (settings.items.length < 2) return null;
    const noun = itemsNoun(settings.items);

    const setType = (setting: (typeof settings.types)[number], checked: boolean) => {
      for (const item of setting.holders) {
        const value = optionsOf(item);
        const types = value?.types ?? [];
        const newTypes = checked ? [...new Set([...types, setting.type])] : types.filter((t) => t !== setting.type);
        setItemOptions(item, withTypes(item, value, newTypes, checked));
      }
    };
    const setSwitch = (setting: (typeof settings.switches)[number], checked: boolean) => {
      for (const item of setting.holders) setItemOptions(item, { ...optionsOf(item), [setting.name]: checked });
    };

    const renderType = (setting: (typeof settings.types)[number]) => {
      const all = setting.on === setting.holders.length;
      const mixed = setting.on > 0 && !all;
      return (
        <button
          key={setting.type}
          type="button"
          aria-pressed={all}
          disabled={isMounted}
          className={cn(typeChipClass(all, isMounted), mixed && "border-[var(--primary-dynamic)]/50 text-foreground")}
          onClick={() => setType(setting, !all)}
        >
          {all ? (
            <Check className="h-3.5 w-3.5 text-[var(--primary-dynamic)]" strokeWidth={3} />
          ) : mixed ? (
            <Minus className="h-3.5 w-3.5 text-[var(--primary-dynamic)]" strokeWidth={3} />
          ) : null}
          {typeLabel(setting.type)}
          {mixed && (
            <span className="text-xs text-muted-foreground tabular-nums">
              {setting.on}/{setting.holders.length}
            </span>
          )}
        </button>
      );
    };

    const nowTypes = settings.types.filter((setting) => !setting.future);
    const futureTypes = settings.types.filter((setting) => setting.future);

    return (
      <section
        className={cn(
          panelClass,
          "border-[color-mix(in_oklab,var(--primary-dynamic)_35%,var(--border))] bg-[color-mix(in_oklab,var(--primary-dynamic)_8%,transparent)]"
        )}
      >
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <span className="font-semibold">
            All {settings.items.length} {noun}
          </span>
          <span className="text-[13px] text-muted-foreground">Changes here apply to every one of them below</span>
        </div>
        {nowTypes.length > 0 && (
          <div className="flex flex-col gap-2">
            <span className={sectionLabelClass}>Image types</span>
            <div className="flex flex-wrap gap-2">{nowTypes.map(renderType)}</div>
          </div>
        )}
        {futureTypes.length > 0 && (
          <div className="flex flex-col gap-2">
            <span className={sectionLabelClass}>Possible future types</span>
            <div className="flex flex-wrap gap-2">{futureTypes.map(renderType)}</div>
          </div>
        )}
        <SettingsGroup help={settings.switches.map((setting) => switchText[setting.name])}>
          {settings.switches.map((setting) => {
            const all = setting.holders.length > 0 && setting.on === setting.holders.length;
            return (
              <SettingPill
                key={setting.name}
                label={switchText[setting.name].label}
                checked={all}
                count={setting.on > 0 && !all ? `${setting.on}/${setting.holders.length}` : undefined}
                disabled={setting.holders.length === 0 || isMounted}
                onCheckedChange={(checked) => setSwitch(setting, checked)}
              />
            );
          })}
        </SettingsGroup>
      </section>
    );
  };

  // The items' images for the preview, and which of them download
  const previewItems = (): PreviewItem[] =>
    formItems.map((item) => {
      const options = optionsOf(item);
      const disabled = itemDisabled(item);
      const types = disabled ? [] : (options?.types ?? []);
      const downloadTypes: string[] = DOWNLOAD_IMAGE_TYPE_OPTIONS.map((opt) => opt.value);
      return {
        key: `${getItemFormKey(item.MediaItem)}-${item.Set.id}`,
        title: item.MediaItem.title,
        images: item.Set.images.filter(
          (image) =>
            downloadTypes.includes(image.type) &&
            isImageAvailable(image, image.type as TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS, item.MediaItem)
        ),
        selected: options?.addToDBOnly ? [] : types,
        waiting: getPossibleFutureAssetTypes(item).filter((type) => types.includes(type)),
      };
    });

  const renderFormItem = (item: FormItemDisplay, allState?: ReturnType<typeof allSettings>) => {
    const isDuplicate = duplicates[getItemFormKey(item.MediaItem)];
    const existingAssetTypes = computeAssetTypes(item);
    const possibleFutureAssetTypes = getPossibleFutureAssetTypes(item);
    // Calculate disabled state
    const isDisabled = Boolean(isDuplicate && isDuplicate.selectedType && isDuplicate.selectedType !== item.Set.type);

    // The types another saved set downloads, by set
    const downloadedElsewhere: {
      set: NonNullable<MediaItem["db_saved_sets"]>[number];
      labels: string[];
      waiting: OtherSetKind; // The other set has no image of the types yet: both wait, or this set has them and takes them
    }[] = [];
    for (const assetType of [...existingAssetTypes, ...possibleFutureAssetTypes]) {
      const set = item.MediaItem?.db_saved_sets?.find((s) => s.id !== item.Set.id && s.selected_types?.[assetType]);
      if (!set) continue;
      const label = DOWNLOAD_IMAGE_TYPE_OPTIONS.find((opt) => opt.value === assetType)?.label ?? assetType;
      const waiting = otherSetKind(set, assetType, possibleFutureAssetTypes.includes(assetType));
      const group = downloadedElsewhere.find((g) => g.set.id === set.id && g.waiting === waiting);
      if (group) group.labels.push(label);
      else downloadedElsewhere.push({ set, labels: [label], waiting });
    }

    // The saved standalone images in spots this set's selected types replace
    const itemKey = getItemFormKey(item.MediaItem);
    const selectedTypes: string[] = watchSelectedOptions?.[itemKey]?.types ?? [];
    const setSpots = new Set(
      item.Set.images
        .filter((img) => img.item_tmdb_id === item.MediaItem.tmdb_id && selectedTypes.includes(img.type))
        .map(imageSpot)
    );
    const standaloneInSpots = savedAssets.filter(
      (asset) =>
        !asset.removed &&
        asset.tmdb_id === item.MediaItem.tmdb_id &&
        asset.library_title === item.MediaItem.library_title &&
        asset.edition === (item.MediaItem.edition ?? "") &&
        setSpots.has(imageSpot(asset))
    );

    // Calculate whether the item is already in the database
    const isInDatabase =
      (item.MediaItem && item.MediaItem.db_saved_sets && item.MediaItem.db_saved_sets.length > 0) || false;

    // Calculate whether the item is already in the database and has this set saved
    const isInDatabaseWithSet =
      isInDatabase &&
      item.MediaItem.db_saved_sets &&
      item.MediaItem.db_saved_sets.some((set) => set.id === item.Set.id);

    // Calculate whether the item has any error tasks
    const itemProgress = progress.items[getItemFormKey(item.MediaItem)];
    const hasErrorTasks = itemProgress ? itemProgress.tasks.some((t) => t.status === "failed") : false;

    // When its job in the Download Queue finishes, the item's poster reloads
    const downloadedJobID = itemProgress?.tasks
      .map((t) => (t.status === "completed" && t.payload.kind === "addToQueue" ? t.payload.jobId : undefined))
      .find((jobID) => jobID !== undefined);
    const allSuccessful = itemProgress
      ? itemProgress.tasks.length > 0 &&
        itemProgress.tasks.every((t) => t.status === "completed" || t.status === "skipped")
      : false;

    // As a row, the item shows what it downloads and opens to its options
    const asRow = !!allState;
    const open = !asRow || openRows.has(itemKey);
    const custom = !!allState && !isDisabled && isCustom(item, allState);
    const options = watchSelectedOptions?.[itemKey];
    const pickedNow = isDisabled ? [] : existingAssetTypes.filter((type) => options?.types?.includes(type));
    const pickedFuture = isDisabled ? [] : possibleFutureAssetTypes.filter((type) => options?.types?.includes(type));
    const summary = isDisabled
      ? "Picked in the other set"
      : pickedNow.length + pickedFuture.length === 0
        ? "Nothing picked"
        : [
            pickedNow.length > 3 ? `${pickedNow.length} types` : pickedNow.map(typeLabel).join(", "),
            pickedFuture.length > 0 ? `${pickedFuture.length} future` : "",
            options?.addToDBOnly ? "database only" : "",
          ]
            .filter(Boolean)
            .join(" · ");
    // The notes the row hides until it's opened
    const rowNotes = [...new Set(downloadedElsewhere.map((group) => group.waiting))].map(
      (kind) => otherSetStyles[kind]
    );

    return (
      <FormField
        key={`${getItemFormKey(item.MediaItem)}-${item.Set.type}`}
        control={form.control}
        name={`selectedOptionsByItem.${getItemFormKey(item.MediaItem)}`}
        render={({ field }) => {
          const optionsDisabled = isDisabled || field.value?.types?.length === 0;
          return (
            <section
              className={cn(
                asRow
                  ? "flex flex-col gap-4 border-b border-border px-4 py-3 transition-colors last:border-b-0"
                  : panelClass,
                hasErrorTasks
                  ? "border-red-500/40 bg-red-500/5"
                  : allSuccessful
                    ? "border-green-500/40 bg-green-500/5"
                    : asRow
                      ? open && "bg-secondary/40"
                      : "border-border bg-secondary/30"
              )}
            >
              {/* The item, and whether it's saved already. As a row, it opens and closes the item's options. */}
              <div
                className={cn("flex flex-wrap items-center gap-3", asRow && "cursor-pointer max-sm:gap-y-1.5")}
                onClick={asRow ? () => toggleRow(itemKey) : undefined}
              >
                <div
                  className={cn(
                    "shrink-0 overflow-hidden rounded-md bg-secondary/40 shadow-md shadow-black/30 ring-1 ring-white/5",
                    asRow ? "w-8" : "w-10"
                  )}
                >
                  {downloadedJobID ? (
                    <AssetImage
                      image={`/api/images/media/item?rating_key=${item.MediaItem.rating_key}&image_type=poster&cb=${downloadedJobID}`}
                      imageType="url"
                      className="w-full"
                      frame={false}
                    />
                  ) : (
                    <AssetImage image={item.MediaItem} imageType="item" className="w-full" frame={false} />
                  )}
                </div>
                <div className={cn("flex min-w-0 flex-1 flex-col", isDisabled && "opacity-50")}>
                  {/* The title opens the item's page */}
                  <Link
                    to="/media-item/"
                    className="line-clamp-2 w-fit font-semibold leading-snug [overflow-wrap:anywhere] hover:text-[var(--primary-dynamic)] hover:underline"
                    onClick={(e) => {
                      e.stopPropagation();
                      setMediaItem(item.MediaItem);
                    }}
                  >
                    {item.MediaItem.title}
                  </Link>
                  <span className="truncate text-[13px] text-muted-foreground">
                    {[/\(\d{4}\)$/.test(item.MediaItem.title) ? "" : item.MediaItem.year, item.MediaItem.library_title]
                      .filter(Boolean)
                      .join(" · ")}
                  </span>
                </div>
                {/* What the row downloads, and whether its options differ from the other items. Under the title on a phone. */}
                {asRow && <span aria-hidden="true" className="hidden h-0 basis-full max-sm:order-1 max-sm:block" />}
                {asRow && (
                  <span className="flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground max-sm:order-2 max-sm:pl-11">
                    {rowNotes.map(({ Icon, color }) => (
                      <Icon key={color} className={cn("h-3.5 w-3.5", color)} />
                    ))}
                    {standaloneInSpots.length > 0 && !options?.addToDBOnly && (
                      <Replace className="h-3.5 w-3.5 text-amber-300" />
                    )}
                    <span className={cn(pickedNow.length > 0 && "text-foreground")}>{summary}</span>
                    {custom && <span className="text-amber-300">· custom</span>}
                  </span>
                )}
                {/* On a phone the chips go on their own line, under the poster */}
                <div
                  className={cn(
                    "flex shrink-0 flex-wrap justify-end gap-1.5 max-sm:basis-full max-sm:justify-start max-sm:empty:hidden",
                    asRow && "max-sm:order-2 max-sm:ml-auto max-sm:basis-auto"
                  )}
                  onClick={(e) => e.stopPropagation()}
                >
                  {isInDatabase && (
                    <Popover modal={true}>
                      <PopoverTrigger asChild>
                        <button
                          type="button"
                          className={cn(
                            statusChipClass,
                            isInDatabaseWithSet ? "bg-green-500/15 text-green-400" : "bg-amber-400/15 text-amber-300"
                          )}
                        >
                          <Database className="h-3 w-3" />
                          {isInDatabaseWithSet ? "Saved" : "Saved in another set"}
                        </button>
                      </PopoverTrigger>
                      <PopoverContent align="end" className="flex w-auto min-w-48 max-w-80 flex-col gap-1 p-1.5">
                        <span className="px-2 pt-1 pb-0.5 text-[11px] font-medium uppercase tracking-wider text-muted-foreground">
                          Your saved sets
                        </span>
                        <div className="flex flex-col">
                          {item.MediaItem.db_saved_sets?.map((set) => (
                            <button
                              key={set.id}
                              type="button"
                              className="flex items-center justify-between gap-4 rounded-md px-2 py-1 text-left text-[13px] hover:bg-secondary cursor-pointer"
                              aria-label={`View saved set ${set.id} ${set.creator ? `by ${set.creator}` : ""}`}
                              onClick={(e) => {
                                e.stopPropagation();
                                setSearchQuery(
                                  `${item.MediaItem.title} Y:${item.MediaItem.year}: ID:${item.MediaItem.tmdb_id}: L:${item.MediaItem.library_title}:`
                                );
                                navigate("/saved-items");
                              }}
                            >
                              <span className="flex min-w-0 items-center gap-1.5">
                                {set.creator && (
                                  <Avatar className="h-[18px] w-[18px] shrink-0 rounded-full">
                                    <AvatarImage
                                      src={`/api/images/mediux/avatar?username=${encodeURIComponent(set.creator)}`}
                                    />
                                    <AvatarFallback>
                                      <User className="h-3 w-3" />
                                    </AvatarFallback>
                                  </Avatar>
                                )}
                                <span className="truncate">{set.creator}</span>
                                {set.creator && <FavoriteRankBadge username={set.creator} />}
                                {set.creator && <span className="shrink-0 text-muted-foreground">·</span>}
                                <span className="shrink-0 text-[var(--primary-dynamic)]">{set.id}</span>
                              </span>
                              {set.id.toString() === item.Set.id.toString() && (
                                <span className="shrink-0 rounded-full bg-green-500/15 px-1.5 py-px text-[11px] text-green-400">
                                  This set
                                </span>
                              )}
                            </button>
                          ))}
                        </div>
                      </PopoverContent>
                    </Popover>
                  )}
                  {baseSetInfo.type === "boxset" &&
                    isDuplicate &&
                    isDuplicate.selectedType !== "" &&
                    isDuplicate.selectedType !== item.Set.type && (
                      <Popover modal={true}>
                        <PopoverTrigger asChild>
                          <button type="button" className={cn(statusChipClass, "bg-amber-400/15 text-amber-300")}>
                            <Layers className="h-3 w-3" />
                            {isDuplicate.selectedType === "movie" ? "In the Movie Set" : "In the Collection Set"}
                          </button>
                        </PopoverTrigger>
                        <PopoverContent className="w-60">
                          <div className="text-sm text-amber-300">
                            This item is selected in the{" "}
                            {isDuplicate.selectedType === "movie" ? "Movie Set" : "Collection Set"}.
                          </div>
                          {(() => {
                            const img = isDuplicate.options.find((o) => o.type === isDuplicate.selectedType)?.image;
                            return (
                              img && (
                                <AssetImage className="mt-2" image={img} imageType="mediux" matchedToItem={false} />
                              )
                            );
                          })()}
                        </PopoverContent>
                      </Popover>
                    )}
                </div>
                {asRow && (
                  <button
                    type="button"
                    aria-label={
                      open ? `Close ${item.MediaItem.title}'s options` : `Open ${item.MediaItem.title}'s options`
                    }
                    aria-expanded={open}
                    className="shrink-0 rounded-md p-1 text-muted-foreground transition-colors hover:text-foreground cursor-pointer"
                  >
                    <ChevronDown className={cn("h-4 w-4 transition-transform", open && "rotate-180")} />
                  </button>
                )}
              </div>

              {open && (
                <>
                  {/* Image types */}
                  <div className="flex flex-col gap-2">
                    <span className={sectionLabelClass}>Image types</span>
                    <div className="flex flex-wrap gap-2">
                      {existingAssetTypes.map((assetType) =>
                        renderFormItemAssetType(
                          field as ControllerRenderProps<
                            {
                              selectedOptionsByItem: Record<string, AssetTypeFormValues>;
                            },
                            `selectedOptionsByItem.${string}`
                          >,
                          assetType,
                          item
                        )
                      )}
                    </div>
                  </div>

                  {possibleFutureAssetTypes.length > 0 && (
                    <div className="flex flex-col gap-2">
                      <div className="flex items-center gap-1">
                        <span className={sectionLabelClass}>Possible future types</span>
                        <HelpIcon label="Possible future types">
                          These image types aren&apos;t in this set yet, or your media server doesn&apos;t have their
                          seasons or episodes yet. Selecting them saves the type for this set, so Auto Download can
                          download them when they&apos;re added.
                        </HelpIcon>
                      </div>
                      <div className="flex flex-wrap gap-2">
                        {possibleFutureAssetTypes.map((assetType) =>
                          renderFormItemAssetType(
                            field as ControllerRenderProps<
                              {
                                selectedOptionsByItem: Record<string, AssetTypeFormValues>;
                              },
                              `selectedOptionsByItem.${string}`
                            >,
                            assetType,
                            item
                          )
                        )}
                      </div>
                    </div>
                  )}

                  {/* Types another saved set downloads */}
                  {downloadedElsewhere.length > 0 && (
                    <div className="flex flex-col gap-1 text-xs">
                      {downloadedElsewhere.map(({ set, labels, waiting }) => {
                        const { Icon, color } = otherSetStyles[waiting];
                        return (
                          <p key={`${set.id}-${waiting}`} className={cn("flex items-start gap-1.5", color)}>
                            <Icon className="mt-px h-3.5 w-3.5 shrink-0" />
                            <span>
                              {labels.join(", ")} {waiting ? "waiting in" : "already downloaded in"} set {set.id}
                              {set.creator ? ` by ${set.creator}` : ""}
                              {waiting === "shared" &&
                                `. Pick ${labels.length === 1 ? "it" : "them"} here too and the first set to get one keeps it.`}
                              {waiting === "takes" &&
                                `. This set has ${labels.length === 1 ? "it" : "them"}, so saving moves ${labels.length === 1 ? "it" : "them"} here.`}
                            </span>
                          </p>
                        );
                      })}
                    </div>
                  )}

                  {/* Saved standalone images this set would replace */}
                  {standaloneInSpots.length > 0 && !field.value?.addToDBOnly && (
                    <div className="flex flex-col gap-2 rounded-lg border border-amber-300/40 bg-amber-300/5 p-3">
                      <p className="flex items-start gap-1.5 text-xs text-amber-300">
                        <Replace className="mt-px h-3.5 w-3.5 shrink-0" />
                        <span>
                          Standalone {makePlural(standaloneInSpots.length, "image")} saved for{" "}
                          {formatImageTypeLabels(
                            standaloneInSpots.map((asset) => ({
                              image_type: asset.type,
                              season_number: asset.season_number,
                              episode_number: asset.episode_number,
                            }))
                          ).join(", ")}
                          . This set replaces {standaloneInSpots.length === 1 ? "it" : "them"} unless you keep{" "}
                          {standaloneInSpots.length === 1 ? "it" : "them"}.
                        </span>
                      </p>
                      <SettingPill
                        label="Keep Standalone Images"
                        className="self-start"
                        checked={keepAssets[itemKey] ?? false}
                        disabled={optionsDisabled}
                        onCheckedChange={(checked) => setKeepAssets((prev) => ({ ...prev, [itemKey]: checked }))}
                      />
                    </div>
                  )}

                  {/* Settings as pills */}
                  <SettingsGroup
                    help={[
                      { label: "Add to Database Only", description: "Save the set without downloading any images now" },
                      {
                        label: "Auto Download",
                        description: "Check this set for new images and image updates on your Auto Download schedule",
                      },
                      ...(autoUpgradeSets
                        ? [
                            {
                              label: "Auto Upgrade",
                              description: "Replace this set with a favorite creator's set when there is one",
                            },
                          ]
                        : []),
                    ]}
                  >
                    <SettingPill
                      label="Add to Database Only"
                      checked={optionsDisabled ? false : field.value?.addToDBOnly || false}
                      disabled={optionsDisabled}
                      onCheckedChange={(checked) => field.onChange({ ...(field.value ?? {}), addToDBOnly: checked })}
                    />
                    <SettingPill
                      label="Auto Download"
                      checked={optionsDisabled ? false : field.value?.autodownload || false}
                      disabled={optionsDisabled}
                      onCheckedChange={(checked) => field.onChange({ ...(field.value ?? {}), autodownload: checked })}
                    />
                    {/* Only does something while Automatically Upgrade Sets is on */}
                    {autoUpgradeSets && (
                      <SettingPill
                        label="Auto Upgrade"
                        checked={optionsDisabled ? false : field.value?.autoupgrade !== false}
                        disabled={optionsDisabled}
                        onCheckedChange={(checked) => field.onChange({ ...(field.value ?? {}), autoupgrade: checked })}
                      />
                    )}
                  </SettingsGroup>
                  {custom && allState && (
                    <button
                      type="button"
                      className="self-end text-xs text-[var(--primary-dynamic)] hover:underline cursor-pointer"
                      onClick={() => matchOthers(item, allState)}
                    >
                      Match the other {itemsNoun(allState.items)}
                    </button>
                  )}
                </>
              )}
            </section>
          );
        }}
      />
    );
  };

  const createDBItem = (
    item: FormItemDisplay,
    options: z.infer<typeof formSchema>["selectedOptionsByItem"][string],
    latestMediaItem: MediaItem
  ): {
    dbItem: DBSavedItem;
  } => {
    return {
      dbItem: {
        media_item: latestMediaItem,
        poster_sets: [
          {
            id: item.Set.id,
            type: item.Set.type,
            title: item.Set.title,
            creator: item.Set.creator,
            date_created: item.Set.date_created,
            date_updated: item.Set.date_updated,
            download_count: item.Set.download_count,
            images: item.Set.images,
            selected_types: {
              poster: options.types?.includes("poster") || false,
              backdrop: options.types?.includes("backdrop") || false,
              logo: options.types?.includes("logo") || false,
              square_art: options.types?.includes("square_art") || false,
              thumb: options.types?.includes("thumb") || false,
              season_poster: options.types?.includes("season_poster") || false,
              season_backdrop: options.types?.includes("season_backdrop") || false,
              titlecard: options.types?.includes("titlecard") || false,
            },
            auto_download: options.autodownload || false,
            auto_add_new_collection_items: autoAddNewCollectionItems,
            no_auto_upgrade: options.autoupgrade === false,
            last_downloaded: "",
            to_delete: false,
          },
        ],
        keep_assets: keepAssets[getItemFormKey(item.MediaItem)] || undefined,
      },
    };
  };

  // Compute how many tasks we *expect* to run before starting
  const computePlannedTotal = (data: z.infer<typeof formSchema>) => {
    let total = 0;

    for (const item of formItems) {
      const selected = data.selectedOptionsByItem[getItemFormKey(item.MediaItem)];
      if (!selected) continue;

      // Skip duplicates that aren't selected
      if (
        (item.Set.type === "movie" || item.Set.type === "collection") &&
        duplicates[getItemFormKey(item.MediaItem)]?.selectedType &&
        duplicates[getItemFormKey(item.MediaItem)].selectedType !== item.Set.type
      ) {
        continue;
      }

      // Nothing selected and not DB-only => no tasks
      if ((selected.types?.length ?? 0) === 0 && !selected.addToDBOnly) continue;

      // DB-only => just one task
      if (selected.addToDBOnly) {
        total += 1;
        continue;
      }

      // The images the item's job downloads
      total += queuedImageCount(item.Set.images, selected.types ?? [], item.MediaItem);
    }

    // The collection's own images
    if (collectionImages) {
      total += data.collectionTypes?.length ?? 0;
    }

    return total;
  };

  const onSubmit = async (data: z.infer<typeof formSchema>) => {
    if (isMounted) return;
    cancelRef.current = false;

    const startTime = Date.now();

    try {
      setIsMounted(true);
      setButtonTexts({
        cancel: "Cancel",
        download: "Starting...",
      });
      resetProgress();
      // Reset + set the planned total up front (fixed total)
      const plannedTotal = computePlannedTotal(data);
      setProgress({
        currentText: "Starting...",
        totalPlanned: plannedTotal,
        items: {},
      });

      log("INFO", "Download Modal", "Debug Info", "Form submitted with data:", data);
      log("INFO", "Download Modal", "Debug Info", "Progress:", progress);
      log("INFO", "Download Modal", "Debug Info", "Selected Types:", { watchSelectedOptions });
      log("INFO", "Download Modal", "Debug Info", "Auto Add New Collection Items:", autoAddNewCollectionItems);

      // Follow the jobs in the Download Queue from the start, so none of their updates are missed
      queueJobsRef.current = {};
      finishedJobsRef.current = {};
      setJobProgress({});
      setWaitingJobs(0);
      setFollowingQueue(true);

      // The collection images get their own job
      const selectedCollectionImages = collectionImages
        ? (data.collectionTypes ?? [])
            .map((type) => collectionImages.images.find((img) => img.type === type))
            .filter((img): img is CollectionItemImageFile => img !== undefined)
        : [];
      const queuedCollectionImages =
        collectionImages && selectedCollectionImages.length > 0
          ? {
              collection: targetCollection ?? collectionImages.collection,
              images: selectedCollectionImages,
              set: setSummary,
              collection_id: baseSetInfo.collection_id,
            }
          : undefined;

      // Every item goes to the server in one request. The queue gets each item's latest details when it runs.
      type PlannedEntry = {
        taskId: string;
        item: FormItemDisplay;
        payload: AddToDBTaskPayload | AddToQueueTaskPayload;
      };
      const planned: PlannedEntry[] = [];
      for (const item of formItems) {
        const itemKey = getItemFormKey(item.MediaItem);
        const selectedOptions = data.selectedOptionsByItem[itemKey];

        // If no types are selected and not set to "Add to DB Only", skip this item
        if (!selectedOptions || (selectedOptions.types?.length === 0 && !selectedOptions.addToDBOnly)) continue;

        // If the item set is a movie or collection, and the other one is selected for it, skip it
        const duplicate = duplicates[itemKey];
        if (
          (item.Set.type === "movie" || item.Set.type === "collection") &&
          duplicate?.selectedType &&
          duplicate.selectedType !== item.Set.type
        ) {
          continue;
        }

        upsertItem(itemKey, item.MediaItem.title);
        const { dbItem } = createDBItem(item, selectedOptions, item.MediaItem);
        const taskId = newId();

        if (selectedOptions.addToDBOnly) {
          const payload: AddToDBTaskPayload = {
            kind: "addToDB",
            itemKey,
            itemTitle: item.MediaItem.title,
            mediaItem: dbItem.media_item,
            posterSet: dbItem.poster_sets[0],
            addToDBOnly: true,
          };
          addTask(itemKey, item.MediaItem.title, {
            id: taskId,
            status: "in-progress",
            label: `Add "${item.MediaItem.title}" to DB`,
            attempts: 1,
            payload,
          });
          planned.push({ taskId, item, payload });
          continue;
        }

        const payload: AddToQueueTaskPayload = {
          kind: "addToQueue",
          itemKey,
          itemTitle: item.MediaItem.title,
          dbItem: { ...dbItem, source: "download_window" },
          imageCount: queuedImageCount(item.Set.images, selectedOptions.types, item.MediaItem),
          formItem: item,
        };
        addTask(itemKey, item.MediaItem.title, {
          id: taskId,
          status: "in-progress",
          label: `Download "${item.MediaItem.title}" in the Download Queue`,
          attempts: 1,
          payload,
        });
        planned.push({ taskId, item, payload });
      }

      // The collection images get their own job, listed by the collection
      let collectionTask: { taskId: string; payload: AddToQueueTaskPayload } | undefined;
      if (queuedCollectionImages && formItems.length > 0) {
        const payload: AddToQueueTaskPayload = {
          kind: "addToQueue",
          itemKey: COLLECTION_PROGRESS_KEY,
          itemTitle: queuedCollectionImages.collection.title,
          dbItem: {
            media_item: formItems[0].MediaItem,
            poster_sets: [],
            collection_images: queuedCollectionImages,
            source: "download_window",
          },
          imageCount: queuedCollectionImages.images.length,
        };
        collectionTask = { taskId: newId(), payload };
        addTask(COLLECTION_PROGRESS_KEY, queuedCollectionImages.collection.title, {
          id: collectionTask.taskId,
          status: "in-progress",
          label: `Download the "${queuedCollectionImages.collection.title}" collection images in the Download Queue`,
          attempts: 1,
          payload,
        });
      }

      setCurrentText("Adding to the Download Queue", "Adding to the queue");
      const response = await SubmitDownloadWindow({
        entries: planned.map(({ payload }) =>
          payload.kind === "addToDB"
            ? { item: { media_item: payload.mediaItem, poster_sets: [payload.posterSet] }, add_to_db_only: true }
            : { item: payload.dbItem, add_to_db_only: false }
        ),
        auto_add_new_collection_items: autoAddNewCollectionItems,
        collection_images: collectionTask?.payload.dbItem,
        // A collection the media server doesn't have is created first, for the collection images
        create_collection:
          collectionTask && creatingCollection && newCollection
            ? {
                movie_tmdb_id: newCollection.movies[0].tmdb_id,
                library_title: newCollection.library_title,
                title: newCollection.title,
              }
            : undefined,
      });

      // What happened to an entry: a job to follow, saved, or an error
      const settle = (
        taskId: string,
        payload: AddToDBTaskPayload | AddToQueueTaskPayload,
        result: DownloadWindowResult | undefined,
        item?: FormItemDisplay
      ) => {
        const failed = (error: string) =>
          updateTask(taskId, (t) => ({
            ...t,
            status: "failed",
            error: `"${payload.itemTitle}" - ${payload.kind === "addToDB" ? "Add to DB" : "Add to queue"} failed - ${error}`,
          }));
        if (response.status === "error" || !result) {
          failed(response.error?.message || "Unknown error");
        } else if (result.error) {
          failed(result.error);
        } else if (payload.kind === "addToDB") {
          updateTask(taskId, (t) => ({ ...t, status: "completed" }));
          if (item)
            markItemSaved(result.saved_item?.media_item ?? item.MediaItem, item, payload.posterSet.selected_types);
        } else if (result.job_id) {
          followQueueJob(taskId, { ...payload, jobId: result.job_id });
        }
      };
      if (response.data?.created_collection) onCollectionCreated?.(response.data.created_collection);
      planned.forEach(({ taskId, item, payload }, i) => settle(taskId, payload, response.data?.results[i], item));
      if (collectionTask) settle(collectionTask.taskId, collectionTask.payload, response.data?.collection);

      // The total is the queued images now, and the window is done when the queue finishes its jobs
      setProgress((prev) => ({ ...prev, totalPlanned: 0 }));
      setCurrentText("Waiting for the Download Queue", "Waiting for the queue");
      setButtonTexts({ cancel: "Close", download: "Downloading..." });
      setQueuingDone(true);

      const timeTaken = (Date.now() - startTime) / 1000;
      log("INFO", "Download Modal", "Debug Info", `Added to the Download Queue in ${timeTaken.toFixed(2)} seconds.`);
    } catch (error) {
      const taskId = newId();
      addTask("general", "General", {
        id: taskId,
        status: "failed",
        label: "Unexpected error",
        attempts: 1,
        error: error instanceof Error ? error.message : "An unknown error occurred",
        payload: { kind: "note", itemKey: "general", itemTitle: "General" },
      });

      setButtonTexts({
        cancel: "Close",
        download: "Retry Download",
      });
      setIsMounted(false);
    }
  };

  // The All card's settings, when the items are rows
  const allState = useRows ? allSettings() : undefined;

  // The items only added to the database, for the footer's pill
  const dbOnlyTitles = formItems
    .filter((item) => watchSelectedOptions?.[getItemFormKey(item.MediaItem)]?.addToDBOnly)
    .map((item) =>
      showLibraryNames ? `${item.MediaItem.title} (${item.MediaItem.library_title})` : item.MediaItem.title
    );

  return (
    <Dialog
      onOpenChange={(open) => {
        if (open) {
          // The selections only reset when the window opens, so a download in progress keeps them
          form.reset(defaultFormValues());
          setAutoAddNewCollectionItems(defaultAutoAddNewCollectionItems);
          setPickedCollectionKey(null);
          setDragY(null);
          setHideSaved(hideSavedDefault);
          setKeepAssets({});
          const onlyItem = allFormItems.length === 1 ? allFormItems[0].MediaItem : undefined;
          void GetSavedAssets(onlyItem).then((resp) => setSavedAssets(resp.data?.assets ?? []));
          setSavedAtOpen(new Set(allFormItems.filter(savedFromCreator).map((item) => getItemFormKey(item.MediaItem))));
          setHideHigherRanked(hideHigherRankedDefault);
          setHigherRankedAtOpen(
            new Set(allFormItems.filter(savedFromHigherRanked).map((item) => getItemFormKey(item.MediaItem)))
          );
        } else {
          handleClose();
        }
      }}
    >
      <DialogTrigger asChild>
        {trigger ?? (
          <Download className="mr-2 h-5 w-5 sm:h-7 sm:w-7 cursor-pointer active:scale-95 hover:text-primary" />
        )}
      </DialogTrigger>

      <DialogPortal>
        <DialogOverlay />
        {/* Tinted by the item's color, much darker. Mixed in oklab so the hue is the item's, not one between it and the base */}
        {/* The header and footer stay put and the middle scrolls */}
        <DialogContent
          className={cn(
            "z-50 flex max-h-[90dvh] w-[calc(100vw-1rem)] flex-col gap-0 overflow-hidden border-[color-mix(in_oklab,var(--primary-dynamic)_20%,var(--border))] bg-[color-mix(in_oklab,var(--primary-dynamic)_9%,oklch(0.12_0.005_270))] p-0 sm:max-w-[640px] [&>*]:min-w-0",
            wide &&
              "max-h-[min(880px,90dvh)] sm:max-w-[1200px] 2xl:max-h-[min(1040px,90dvh)] 2xl:max-w-[1480px] 3xl:max-h-[min(1200px,90dvh)] 3xl:max-w-[1760px] 4xl:max-h-[min(1400px,90dvh)] 4xl:max-w-[2240px]",
            // On a phone it's a sheet from the bottom
            phone &&
              "top-auto bottom-0 left-0 max-h-[92dvh] w-full max-w-none translate-x-0 translate-y-0 rounded-[1rem_1rem_0_0] duration-300 data-[state=closed]:slide-out-to-bottom data-[state=open]:slide-in-from-bottom data-[state=closed]:zoom-out-100! data-[state=open]:zoom-in-100!",
            phone && dragY === null && "transition-[translate]"
          )}
          style={phone && dragY !== null ? { translate: `0 ${dragY}px` } : undefined}
        >
          {/* Drag the handle down to close the sheet */}
          {phone && (
            <div
              aria-hidden="true"
              className="flex shrink-0 cursor-grab touch-none justify-center pt-3 pb-2 select-none"
              onPointerDown={(e) => {
                e.currentTarget.setPointerCapture(e.pointerId);
                dragStartRef.current = e.clientY;
                setDragY(0);
              }}
              onPointerMove={(e) => {
                if (dragY !== null) setDragY(Math.max(0, e.clientY - dragStartRef.current));
              }}
              onPointerUp={() => {
                if ((dragY ?? 0) > 100) closeRef.current?.click();
                else setDragY(null);
              }}
              onPointerCancel={() => setDragY(null)}
            >
              <span className="h-1 w-10 rounded-full bg-muted-foreground/40" />
            </div>
          )}
          <DialogClose ref={closeRef} className="hidden" />
          <DialogHeader className="shrink-0 gap-1 border-b border-border px-4 py-3 pr-12 text-left max-sm:pt-1 sm:px-6 sm:py-4">
            <DialogTitle onClick={LOG_VALUES} className="text-lg [overflow-wrap:anywhere]">
              {baseSetInfo.title}
            </DialogTitle>
            <DialogDescription asChild>
              <div className="flex min-w-0 items-center gap-1.5 text-[13px] text-muted-foreground">
                <Avatar className="h-[18px] w-[18px] shrink-0 rounded-full">
                  <AvatarImage src={`/api/images/mediux/avatar?username=${baseSetInfo.creator}`} />
                  <AvatarFallback>
                    <User className="h-3 w-3" />
                  </AvatarFallback>
                </Avatar>
                <Link to={`/creator/${baseSetInfo.creator}`} className="truncate text-foreground/90 hover:underline">
                  {baseSetInfo.creator}
                </Link>
                <FavoriteRankBadge username={baseSetInfo.creator} />
                <span aria-hidden="true">·</span>
                <Link
                  to={getMediuxBaseUrl()}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="shrink-0 hover:text-[var(--primary-dynamic)]"
                >
                  {baseSetInfo.type === "boxset" ? "Boxset" : "Set"} {baseSetInfo.id}
                </Link>
              </div>
            </DialogDescription>
            {!wide && allFormItems.length > 0 && (
              <SegmentedControl
                ariaLabel="Show"
                className="mt-2 -mr-8 sm:-mr-6"
                value={view}
                onChange={setView}
                options={[
                  { value: "options", label: "Options" },
                  {
                    value: "images",
                    label: `Images${selectedSizes.fileCount > 0 ? ` (${selectedSizes.fileCount})` : ""}`,
                  },
                ]}
              />
            )}
          </DialogHeader>

          {allFormItems.length > 0 ? (
            <Form {...form}>
              <form onSubmit={form.handleSubmit(onSubmit)} className="flex min-h-0 flex-1 flex-col gap-0">
                {/* On a wide screen, what downloads is on the left and the options on the right. Otherwise one of them. */}
                <div
                  className={
                    !wide
                      ? "flex min-h-0 flex-1 flex-col"
                      : cn(
                          "grid min-h-0 flex-1",
                          // With several items the options need the room, with one the images do
                          useRows
                            ? "grid-cols-[300px_minmax(0,1fr)] xl:grid-cols-[360px_minmax(0,1fr)] 2xl:grid-cols-[440px_minmax(0,1fr)] 3xl:grid-cols-[520px_minmax(0,1fr)] 4xl:grid-cols-[640px_minmax(0,1fr)]"
                            : "grid-cols-[minmax(0,1fr)_480px] xl:grid-cols-[minmax(0,1fr)_560px] 2xl:grid-cols-[minmax(0,1fr)_640px] 3xl:grid-cols-[minmax(0,1fr)_720px] 4xl:grid-cols-[minmax(0,1fr)_860px]"
                        )
                  }
                >
                  {(wide || view === "images") && (
                    <aside
                      className={
                        wide
                          ? "min-h-0 overflow-y-auto border-r border-border p-5"
                          : "min-h-0 flex-1 overflow-y-auto p-4 sm:p-6"
                      }
                    >
                      <DownloadPreview
                        roomy={wide ? !useRows : !phone}
                        items={previewItems()}
                        collection={
                          collectionImages && collectionImageTypes.length > 0 && targetCollection
                            ? {
                                title: targetCollection.title,
                                images: collectionImages.images,
                                selected: watchCollectionTypes ?? [],
                              }
                            : undefined
                        }
                      />
                    </aside>
                  )}
                  <div
                    className={cn(
                      "flex min-h-0 flex-col gap-3 overflow-y-auto",
                      wide ? "p-5" : "flex-1 p-4 sm:p-6",
                      !wide && view === "images" && "hidden"
                    )}
                  >
                    {/* Hide the items already saved from the creator, or from a higher ranked one */}
                    {canHideSaved && (savedAtOpen.size > 0 || higherRankedAtOpen.size > 0) && (
                      <div className={cn(panelClass, "flex flex-col gap-3 border-border bg-secondary/30 py-3")}>
                        {savedAtOpen.size > 0 && (
                          <SettingSwitch
                            label="Hide Already Saved"
                            description={`Hide the ${savedAtOpen.size} ${makePlural(savedAtOpen.size, "item")} already saved from ${baseSetInfo.creator}'s sets. Hidden items aren't downloaded.`}
                            checked={hideSaved}
                            disabled={isMounted}
                            onCheckedChange={setHideSaved}
                          />
                        )}
                        {higherRankedAtOpen.size > 0 && (
                          <SettingSwitch
                            label="Hide Already Saved from Higher Ranked Creator"
                            description={`Hide the ${higherRankedAtOpen.size} ${makePlural(higherRankedAtOpen.size, "item")} already saved from a creator ranked above ${baseSetInfo.creator} in your Favorite Creators. Hidden items aren't downloaded.`}
                            checked={hideHigherRanked}
                            disabled={isMounted}
                            onCheckedChange={setHideHigherRanked}
                          />
                        )}
                      </div>
                    )}
                    {formItems.length === 0 && (
                      <p className="py-2 text-center text-sm text-muted-foreground">
                        Everything in this box set is already saved from {baseSetInfo.creator}
                        {hideHigherRanked && higherRankedAtOpen.size > 0 ? " or a higher ranked creator" : ""}.
                      </p>
                    )}
                    {allState && renderAllItemsCard(allState)}

                    {/* The collection's own poster and backdrop */}
                    {collectionImages &&
                      collectionImageTypes.length > 0 &&
                      targetCollection &&
                      renderCollectionImages(targetCollection, creatingCollection ? newCollection : undefined)}

                    {/* Form Items, as rows under the All card on a wide screen */}
                    {allState ? (
                      <div className="shrink-0 overflow-hidden rounded-xl border border-border bg-secondary/30">
                        {formItems.map((item) => renderFormItem(item, allState))}
                      </div>
                    ) : (
                      formItems.map((item) => renderFormItem(item))
                    )}

                    {/* If the all items have no types selected, show a message */}
                    {formItems.every(
                      (item) =>
                        !watchSelectedOptions?.[getItemFormKey(item.MediaItem)]?.types?.length &&
                        !watchSelectedOptions?.[getItemFormKey(item.MediaItem)]?.addToDBOnly
                    ) &&
                      !watchCollectionTypes?.length && (
                        <div className="text-sm text-red-400">
                          No image types selected for download. Please select at least one image type to download.
                        </div>
                      )}

                    {/* Auto Add New Collection Items 
									Only show this button if the set is a collection and all of the items are movies that have Autodownload enabled and not set to Add to DB Only
								*/}
                    {baseSetInfo.type === "collection" &&
                      formItems.every(
                        (item) =>
                          item.MediaItem.type === "movie" &&
                          watchSelectedOptions?.[getItemFormKey(item.MediaItem)]?.autodownload &&
                          !watchSelectedOptions?.[getItemFormKey(item.MediaItem)]?.addToDBOnly
                      ) && (
                        <section className={cn(panelClass, "border-border bg-secondary/30")}>
                          <SettingSwitch
                            label="Auto Add New Collection Items"
                            description="Download the images for movies added to this collection later"
                            checked={autoAddNewCollectionItems}
                            onCheckedChange={(checked) => setAutoAddNewCollectionItems(checked)}
                          />
                        </section>
                      )}
                  </div>
                </div>

                <div className="flex shrink-0 flex-col gap-2 border-t border-border px-4 py-3 empty:hidden sm:px-6">
                  {/* Progress Bar */}
                  {Object.values(progress.items).some((i) => i.tasks.length > 0) &&
                    (() => {
                      const overall = getOverallProgress(progress, jobProgress);
                      const errors = getErrorsByItem(progress);
                      const hasErrors = errors.length > 0;

                      return (
                        <DownloadProgressBar
                          value={overall}
                          label={progress.currentText}
                          shortLabel={progress.currentShortText}
                          hasErrors={hasErrors}
                        />
                      );
                    })()}

                  {/* Errors */}
                  {getErrorsByItem(progress).length > 0 && (
                    <div className="my-2">
                      {(() => {
                        const grouped = getErrorsByItem(progress);
                        const errorCount = grouped.reduce((acc, g) => acc + g.errors.length, 0);

                        return (
                          <Accordion type="single" collapsible>
                            <AccordionItem value="errors">
                              <AccordionTrigger className={cn("text-destructive justify-start gap-2 [&>svg]:ml-0")}>
                                Errors ({errorCount})
                              </AccordionTrigger>
                              <AccordionContent>
                                <div className="flex flex-col space-y-2">
                                  {grouped.map((g) => (
                                    <div key={g.itemKey} className="flex flex-col space-y-2">
                                      {g.errors.map((t) => (
                                        <div key={t.id} className="flex items-center text-destructive">
                                          {t.payload.kind !== "note" ? (
                                            <button
                                              type="button"
                                              className="mr-2 h-4 w-4 text-yellow-500 cursor-pointer"
                                              onClick={() => retryTask(t.id)}
                                              aria-label="Retry"
                                            >
                                              <RefreshCcw className="h-4 w-4" />
                                            </button>
                                          ) : (
                                            <span className="mr-1 h-4 w-4">
                                              <X className="h-4 w-4" />
                                            </span>
                                          )}
                                          <span>{t.error || t.label}</span>
                                        </div>
                                      ))}
                                    </div>
                                  ))}
                                </div>
                              </AccordionContent>
                            </AccordionItem>
                          </Accordion>
                        );
                      })()}
                    </div>
                  )}
                </div>

                <DialogFooter
                  className={cn(
                    "shrink-0 flex-row flex-wrap items-center gap-2 border-t border-border px-4 py-3 max-sm:pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:flex-nowrap sm:justify-between sm:gap-3 sm:px-6 sm:py-4"
                  )}
                >
                  {/* The count and size, on two lines on a phone */}
                  {selectedSizes.fileCount > 0 &&
                    formItems.some((item) => !watchSelectedOptions?.[getItemFormKey(item.MediaItem)]?.addToDBOnly) && (
                      <span className="flex min-w-0 flex-col text-xs leading-snug text-muted-foreground tabular-nums sm:flex-row sm:gap-1.5 sm:text-sm">
                        <span>
                          {selectedSizes.fileCount} {selectedSizes.fileCount === 1 ? "image" : "images"}
                        </span>
                        <span aria-hidden="true" className="hidden sm:inline">
                          ·
                        </span>
                        <span>~{formatDownloadSize(selectedSizes.downloadSize)}</span>
                        {savesOnly && (
                          <>
                            <span aria-hidden="true" className="hidden sm:inline">
                              ·
                            </span>
                            <span>Saved only, not applied</span>
                          </>
                        )}
                      </span>
                    )}
                  {/* The notes, as pills that open to the whole note. On their own line on a phone. */}
                  {(sharedLibraryTitles.length > 1 || dbOnlyTitles.length > 0) && (
                    <div className="flex min-w-0 flex-wrap items-center gap-1.5 max-sm:order-first max-sm:basis-full">
                      {sharedLibraryTitles.length > 1 && (
                        <Popover>
                          <PopoverTrigger asChild>
                            <button type="button" className={footerPillClass}>
                              <Library className="h-3.5 w-3.5 text-[var(--primary-dynamic)]" />
                              Applies in {sharedLibraryTitles.length} libraries
                            </button>
                          </PopoverTrigger>
                          <PopoverContent side="top" align="start" className="w-72 text-xs leading-snug">
                            This applies to all versions of this item in all libraries: {sharedLibraryTitles.join(", ")}
                          </PopoverContent>
                        </Popover>
                      )}
                      {dbOnlyTitles.length > 0 && (
                        <Popover>
                          <PopoverTrigger asChild>
                            <button type="button" className={footerPillClass}>
                              <DatabaseZap className="h-3.5 w-3.5 text-amber-300" />
                              {dbOnlyTitles.length === 1 && formItems.length === 1
                                ? "Database only"
                                : `${dbOnlyTitles.length} database only`}
                            </button>
                          </PopoverTrigger>
                          <PopoverContent
                            side="top"
                            align="start"
                            className="flex w-72 flex-col gap-1.5 text-xs leading-snug"
                          >
                            <span>Added to the database without downloading any images:</span>
                            <ul className="flex flex-col gap-0.5 font-medium text-amber-300">
                              {dbOnlyTitles.map((title) => (
                                <li key={title}>{title}</li>
                              ))}
                            </ul>
                          </PopoverContent>
                        </Popover>
                      )}
                    </div>
                  )}
                  <div className="ml-auto flex shrink-0 gap-2">
                    {/* Cancel button to close the modal */}
                    <DialogClose asChild>
                      <Button
                        className="cursor-pointer"
                        variant="outline"
                        onClick={() => {
                          handleClose();
                        }}
                      >
                        {buttonTexts.cancel}
                      </Button>
                    </DialogClose>

                    {/* Download button to display download info */}
                    {
                      // Only show if at least one item has types selected or is set to "Add to DB Only"
                      formItems.some(
                        (item) =>
                          watchSelectedOptions?.[getItemFormKey(item.MediaItem)]?.types?.length > 0 ||
                          watchSelectedOptions?.[getItemFormKey(item.MediaItem)]?.addToDBOnly
                      ) && (
                        <Button
                          className="cursor-pointer"
                          disabled={
                            // Disable if no items are selected and nothing is set to "Add to DB Only"
                            (selectedSizes.fileCount === 0 &&
                              formItems.every(
                                (item) =>
                                  !watchSelectedOptions[getItemFormKey(item.MediaItem)].types.length &&
                                  !watchSelectedOptions[getItemFormKey(item.MediaItem)].addToDBOnly
                              )) ||
                            isMounted
                          }
                        >
                          {(() => {
                            const isBusy =
                              buttonTexts.download.startsWith("Starting") ||
                              buttonTexts.download.startsWith("Adding") ||
                              buttonTexts.download.startsWith("Downloading");

                            const { done, total } = getOverallCounts(progress, jobProgress);

                            if (isBusy) {
                              return (
                                <>
                                  <Loader className="h-4 w-4 animate-spin" />
                                  {progress.totalPlanned > 0 && done !== total && (
                                    <span className="ml-2 opacity-80 tabular-nums">
                                      {done}/{total}
                                    </span>
                                  )}
                                </>
                              );
                            }

                            return (
                              <>
                                {buttonTexts.download === "Redownload" ? (
                                  <RefreshCcw className="h-4 w-4" />
                                ) : buttonTexts.download === "Download" ||
                                  buttonTexts.download === "Download Again" ||
                                  buttonTexts.download === "Retry Download" ? (
                                  <Download className="h-4 w-4" />
                                ) : buttonTexts.download === "Add to Database" ? (
                                  <DatabaseZap className="h-4 w-4" />
                                ) : null}
                                {buttonTexts.download}
                              </>
                            );
                          })()}
                        </Button>
                      )
                    }

                    {/* Reset Form button: If the all items have no types selected and nothing is set to "Add to DB Only" */}
                    {formItems.every(
                      (item) =>
                        !watchSelectedOptions?.[getItemFormKey(item.MediaItem)]?.types?.length &&
                        !watchSelectedOptions?.[getItemFormKey(item.MediaItem)]?.addToDBOnly
                    ) && (
                      <Button
                        className="cursor-pointer"
                        variant="secondary"
                        onClick={() => {
                          form.reset();
                          setSelectedSizes({
                            fileCount: 0,
                            downloadSize: 0,
                            poster: 0,
                            backdrop: 0,
                            logo: 0,
                            square_art: 0,
                            thumb: 0,
                            season_poster: 0,
                            season_backdrop: 0,
                            titlecard: 0,
                          });
                          resetProgress();
                          setDuplicates({});
                        }}
                      >
                        <OctagonMinus className="h-4 w-4" />
                        Reset Form
                      </Button>
                    )}
                  </div>
                </DialogFooter>
              </form>
            </Form>
          ) : (
            <div className="p-4 text-center">
              <Lead className="text-md text-muted-foreground mb-2">No items found in this set.</Lead>
              <p className="text-sm text-muted-foreground">
                Please ensure the set has items with images available for download.
              </p>
            </div>
          )}
        </DialogContent>
      </DialogPortal>
    </Dialog>
  );
};

export default DownloadModal;
