import { formatDateAndTime } from "@/helper/format-date-last-updates";
import { pluralImageType } from "@/helper/format-image-type";
import { Download, Film, Gauge, LayoutGrid, Library, MousePointerClick, Tv } from "lucide-react";

import React from "react";

import { FavoriteCreatorsCard } from "@/components/settings-onboarding/FavoriteCreators";
import { FollowedHiddenCreatorsCard } from "@/components/settings-onboarding/FollowedHiddenCreators";
import { PreferenceCard, PreferenceRow, PreferenceSwitch } from "@/components/settings-onboarding/preference-card";
import { SegmentedControl, ToggleChips } from "@/components/shared/filter-panel";
import { MediuxLink } from "@/components/shared/mediux-link";
import { type DensityStep, useViewDensity } from "@/components/shared/view-density-context";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";

import { HOME_PAGE_OPTIONS, isHomePage } from "@/lib/home-page";
import { useHasCollections, useOnboardingStore } from "@/lib/stores/global-store-onboarding";
import { useUserPreferencesStore } from "@/lib/stores/global-user-preferences";

import { useSavesLocally } from "@/hooks/use-saves-only";

import type { DateFormat, TimeFormat } from "@/types/config/config";
import {
  DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS,
  DOWNLOAD_IMAGE_TYPE_OPTIONS,
  type TYPE_DOWNLOAD_DEFAULT_TYPE_OPTIONS,
  type TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS,
} from "@/types/ui-options";

const plural = pluralImageType;

// The image types a library's items can have, all of them when the type isn't known yet
const imageTypesFor = (libraryType?: string) =>
  DOWNLOAD_IMAGE_TYPE_OPTIONS.filter(
    (option) => libraryType !== "movie" || ["poster", "backdrop", "logo", "square_art", "thumb"].includes(option.value)
  );

const SIMULTANEOUS_DOWNLOAD_OPTIONS = [1, 2, 3, 4, 5];

// Days a saved item can be missing before its saved sets are removed, 0 keeps them
const REMOVE_MISSING_OPTIONS = [0, 1, 3, 7, 14];

// The days as a choice, like After 30 days
const removeMissingLabel = (days: number) => (days === 0 ? "Never" : `After ${removeMissingDays(days)}`);

// The days alone, like 30 days, for the narrow dropdown on phones
const removeMissingDays = (days: number) => (days === 0 ? "Never" : `${days} ${days === 1 ? "day" : "days"}`);

const DATE_FORMAT_OPTIONS: { value: DateFormat; label: string }[] = [
  { value: "auto", label: "Automatic" },
  { value: "mdy", label: "MM/DD/YYYY" },
  { value: "dmy", label: "DD/MM/YYYY" },
  { value: "ymd", label: "YYYY-MM-DD" },
];

const TIME_FORMAT_OPTIONS: { value: TimeFormat; label: string }[] = [
  { value: "auto", label: "Automatic" },
  { value: "12h", label: "12-hour" },
  { value: "24h", label: "24-hour" },
];

const DENSITY_OPTIONS: { value: DensityStep; label: string }[] = [
  { value: 0, label: "Compact" },
  { value: 1, label: "Comfortable" },
  { value: 2, label: "Spacious" },
];

export function UserPreferencesCard() {
  const downloadDefaults = useUserPreferencesStore((state) => state.downloadDefaults);
  const setDownloadDefaults = useUserPreferencesStore((state) => state.setDownloadDefaults);
  const showOnlyDownloadDefaults = useUserPreferencesStore((state) => state.showOnlyDownloadDefaults);
  const setShowOnlyDownloadDefaults = useUserPreferencesStore((state) => state.setShowOnlyDownloadDefaults);
  const showDateModified = useUserPreferencesStore((state) => state.showDateModified);
  const setShowDateModified = useUserPreferencesStore((state) => state.setShowDateModified);
  const showImageName = useUserPreferencesStore((state) => state.showImageName);
  const setShowImageName = useUserPreferencesStore((state) => state.setShowImageName);
  const rotateSearchHints = useUserPreferencesStore((state) => state.rotateSearchHints);
  const setRotateSearchHints = useUserPreferencesStore((state) => state.setRotateSearchHints);
  const defaultAddToDBOnly = useUserPreferencesStore((state) => state.defaultAddToDBOnly);
  const setDefaultAddToDBOnly = useUserPreferencesStore((state) => state.setDefaultAddToDBOnly);
  const defaultAutoAddNewCollectionItems = useUserPreferencesStore((state) => state.defaultAutoAddNewCollectionItems);
  const setDefaultAutoAddNewCollectionItems = useUserPreferencesStore(
    (state) => state.setDefaultAutoAddNewCollectionItems
  );
  const defaultAutoUpgrade = useUserPreferencesStore((state) => state.defaultAutoUpgrade);
  const setDefaultAutoUpgrade = useUserPreferencesStore((state) => state.setDefaultAutoUpgrade);
  const defaultCollectionAutoDownload = useUserPreferencesStore((state) => state.defaultCollectionAutoDownload);
  const setDefaultCollectionAutoDownload = useUserPreferencesStore((state) => state.setDefaultCollectionAutoDownload);
  const homePage = useUserPreferencesStore((state) => state.homePage);
  const setHomePage = useUserPreferencesStore((state) => state.setHomePage);
  const dateFormat = useUserPreferencesStore((state) => state.dateFormat);
  const setDateFormat = useUserPreferencesStore((state) => state.setDateFormat);
  const timeFormat = useUserPreferencesStore((state) => state.timeFormat);
  const setTimeFormat = useUserPreferencesStore((state) => state.setTimeFormat);

  // The collection image types only apply to media server collections
  const hasCollections = useHasCollections();
  const createsCollections = useOnboardingStore((state) => state.status?.current_setup?.media_server?.type !== "Tofa");
  const stripCollectionSuffix = useUserPreferencesStore((state) => state.stripCollectionSuffix);
  const setStripCollectionSuffix = useUserPreferencesStore((state) => state.setStripCollectionSuffix);

  const { densityStep, setDensityStep } = useViewDensity();

  const applyImages = useUserPreferencesStore((state) => state.applyImages);
  const setApplyImages = useUserPreferencesStore((state) => state.setApplyImages);
  // Images are only saved when there's a folder to save them in
  const savesLocally = useSavesLocally();

  const removeMissingAfterDays = useUserPreferencesStore((state) => state.removeMissingSavedItemsAfterDays);
  const setRemoveMissingAfterDays = useUserPreferencesStore((state) => state.setRemoveMissingSavedItemsAfterDays);
  // A value set in the config file is shown too
  const removeMissingOptions = [...new Set([...REMOVE_MISSING_OPTIONS, removeMissingAfterDays])].sort((a, b) => a - b);

  const simultaneousDownloads = useUserPreferencesStore((state) => state.simultaneousDownloads);
  const setSimultaneousDownloads = useUserPreferencesStore((state) => state.setSimultaneousDownloads);
  // A value set in the config file is shown too
  const simultaneousOptions = [...new Set([...SIMULTANEOUS_DOWNLOAD_OPTIONS, simultaneousDownloads])]
    .sort((a, b) => a - b)
    .map((n) => ({ value: n, label: String(n) }));

  // The item and collection image types are picked apart, but saved in one list
  const itemTypes = downloadDefaults.filter(
    (type): type is TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS => !type.startsWith("collection_")
  );
  const collectionTypes = downloadDefaults.filter((type) => type.startsWith("collection_"));
  const setItemTypes = (types: TYPE_DOWNLOAD_DEFAULT_TYPE_OPTIONS[]) =>
    setDownloadDefaults([...types, ...collectionTypes]);
  const setCollectionTypes = (types: TYPE_DOWNLOAD_DEFAULT_TYPE_OPTIONS[]) =>
    setDownloadDefaults([...itemTypes, ...types]);

  return (
    <div className="space-y-5">
      <PreferenceCard
        icon={Download}
        title="Download Defaults"
        help="The image types ticked when you download a set. Automatic downloads and upgrades use them too."
      >
        <PreferenceRow label="Default Image Types" description="Used for every library without its own." stacked>
          <ToggleChips
            options={DOWNLOAD_IMAGE_TYPE_OPTIONS.map((option) => ({
              value: option.value,
              label: plural(option.label),
            }))}
            values={itemTypes}
            onChange={setItemTypes}
            minSelected={1}
          />
        </PreferenceRow>

        {hasCollections && (
          <PreferenceRow
            label="Collection Images"
            help="A collection set's own poster and backdrop, for every library."
            stacked
          >
            <ToggleChips
              options={DOWNLOAD_COLLECTION_IMAGE_TYPE_OPTIONS.map((option) => ({
                value: option.value,
                label: plural(option.label),
              }))}
              values={collectionTypes}
              onChange={setCollectionTypes}
            />
          </PreferenceRow>
        )}

        <PreferenceRow label="Libraries" description="Give a library its own default image types." stacked>
          <LibraryDownloadDefaults mainItemTypes={itemTypes} />
        </PreferenceRow>
      </PreferenceCard>

      <PreferenceCard icon={Gauge} title="Downloads">
        <PreferenceRow
          label="Simultaneous Downloads"
          description="Images downloaded at once."
          help="How many images each download gets at once. The Download Queue also downloads this many sets at once."
          stackOnPhones
        >
          <SegmentedControl
            ariaLabel="Simultaneous Downloads"
            options={simultaneousOptions}
            value={simultaneousDownloads}
            onChange={setSimultaneousDownloads}
            className="w-64 max-sm:w-full"
          />
        </PreferenceRow>
        <PreferenceSwitch
          label="Apply Images to Media Server"
          description={
            !savesLocally
              ? "Always on while Save Images Locally is off, as the images would go nowhere."
              : applyImages
                ? "Images are saved next to your media and applied to your media servers."
                : "Images are only saved next to your media. Your media servers aren't changed."
          }
          help="Turn it off to let your media server pick up the saved files itself. Labels, tags and the Plex Event Listener's re-apply are skipped while it's off. Collection images are still applied."
          checked={applyImages || !savesLocally}
          disabled={!savesLocally}
          onCheckedChange={setApplyImages}
        />
        {createsCollections && (
          <PreferenceSwitch
            label="Remove Collection Suffix"
            description="Shorten names like “Spirit Collection” to “Spirit” when aura creates a collection."
            help="Applies to all libraries. Asset folders named after the collection use the shorter name too, which helps with Kometa. Existing collections and folders keep their names."
            checked={stripCollectionSuffix}
            onCheckedChange={setStripCollectionSuffix}
          />
        )}
        <PreferenceRow
          label="Remove Missing Saved Sets"
          description={
            removeMissingAfterDays > 0
              ? `Saved sets of items missing from your main media server are removed ${removeMissingLabel(removeMissingAfterDays).toLowerCase()}.`
              : "Saved sets of items missing from your main media server are kept."
          }
          help="Auto Download skips a missing item with a warning. If it comes back before then, nothing changes. The Not on server filter on the Saved Items page shows the missing items."
        >
          <Select
            value={String(removeMissingAfterDays)}
            onValueChange={(value) => setRemoveMissingAfterDays(Number(value))}
          >
            <SelectTrigger aria-label="Remove Missing Saved Sets" className="h-9 w-28 cursor-pointer sm:w-44">
              {/* Narrower on phones so the title fits */}
              <SelectValue>
                <span className="sm:hidden">{removeMissingDays(removeMissingAfterDays)}</span>
                <span className="hidden sm:inline">{removeMissingLabel(removeMissingAfterDays)}</span>
              </SelectValue>
            </SelectTrigger>
            <SelectContent>
              {removeMissingOptions.map((days) => (
                <SelectItem key={days} value={String(days)} className="cursor-pointer">
                  {removeMissingLabel(days)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </PreferenceRow>
      </PreferenceCard>

      <PreferenceCard icon={MousePointerClick} title="Download Window" description="What's turned on when it opens.">
        <PreferenceSwitch
          label="Add to Database Only"
          description="Save the sets without downloading any images."
          checked={defaultAddToDBOnly}
          onCheckedChange={setDefaultAddToDBOnly}
        />
        <PreferenceSwitch
          label="Auto Upgrade"
          description="Automatically upgrade sets to a higher ranked favorite creator."
          help="A higher ranked favorite creator can replace the set's images later, while Automatically Upgrade Sets is on. An image type your saved sets are still waiting on is filled from any favorite creator's set that has it."
          checked={defaultAutoUpgrade}
          onCheckedChange={setDefaultAutoUpgrade}
        />
        {hasCollections && (
          <PreferenceSwitch
            label="Auto Add New Collection Items"
            description="Movies added to a collection later get their images from the set."
            checked={defaultAutoAddNewCollectionItems}
            onCheckedChange={setDefaultAutoAddNewCollectionItems}
          />
        )}
        {hasCollections && (
          <PreferenceSwitch
            label="Auto Download Saved Collections"
            description={
              <>
                A collection&apos;s poster and backdrop get updates from <MediuxLink /> once you download them.
              </>
            }
            help="Each saved collection can be changed on the Collections tab of the Saved Items page."
            checked={defaultCollectionAutoDownload}
            onCheckedChange={setDefaultCollectionAutoDownload}
          />
        )}
      </PreferenceCard>

      <PreferenceCard icon={LayoutGrid} title="Display">
        <PreferenceRow
          label="Home Page"
          description="The page aura opens on, and where the aura logo goes."
          help="Collections uses the Dashboard when your media server has no collections."
        >
          <Select value={homePage} onValueChange={(value) => isHomePage(value) && setHomePage(value)}>
            <SelectTrigger aria-label="Home Page" className="h-9 w-44 cursor-pointer">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {HOME_PAGE_OPTIONS.filter(
                (option) => option.value !== "collections" || hasCollections || homePage === "collections"
              ).map((option) => (
                <SelectItem key={option.value} value={option.value} className="cursor-pointer">
                  {option.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </PreferenceRow>
        <PreferenceRow
          label="Date Format"
          description={`Like ${formatDateAndTime(new Date(), dateFormat, timeFormat)}.`}
          help="Automatic uses your browser's language settings. Dates are shown in aura's time zone."
        >
          <Select value={dateFormat} onValueChange={(value) => setDateFormat(value as DateFormat)}>
            <SelectTrigger aria-label="Date Format" className="h-9 w-44 cursor-pointer">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {DATE_FORMAT_OPTIONS.map((option) => (
                <SelectItem key={option.value} value={option.value} className="cursor-pointer">
                  {option.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </PreferenceRow>
        <PreferenceRow
          label="Time Format"
          description="12-hour times like 1:00 PM, or 24-hour like 13:00."
          help="Automatic uses your browser's language settings."
          stackOnPhones
        >
          <SegmentedControl
            ariaLabel="Time Format"
            options={TIME_FORMAT_OPTIONS}
            value={timeFormat}
            onChange={setTimeFormat}
            className="w-80 max-sm:w-full"
          />
        </PreferenceRow>
        <PreferenceRow label="View Density" description="How crowded the view is." stackOnPhones>
          <SegmentedControl
            ariaLabel="View Density"
            options={DENSITY_OPTIONS}
            value={densityStep}
            onChange={setDensityStep}
            className="w-80 max-sm:w-full"
          />
        </PreferenceRow>
        <PreferenceSwitch
          label="Only Show Download Defaults"
          description="Hide sets without any of the item's Download Defaults."
          help="Hide sets without any of the item's Download Defaults. You can also change it in a page's filters."
          checked={showOnlyDownloadDefaults}
          onCheckedChange={setShowOnlyDownloadDefaults}
        />
        <PreferenceSwitch
          label="Show Date Modified"
          description={
            <>
              When each image last changed on <MediuxLink />, under the image.
            </>
          }
          checked={showDateModified}
          onCheckedChange={setShowDateModified}
        />
        <PreferenceSwitch
          label="Show Image Name"
          description="What each image is, like Alien · Poster, under the image."
          checked={showImageName}
          onCheckedChange={setShowImageName}
        />
        <PreferenceSwitch
          label="Rotating Search Hints"
          description="The search bar cycles through what it searches, like Media Items and Creators. Off shows just Search."
          checked={rotateSearchHints}
          onCheckedChange={setRotateSearchHints}
        />
      </PreferenceCard>

      <FavoriteCreatorsCard />
      <FollowedHiddenCreatorsCard />
    </div>
  );
}

// Each library of the main media server, using the main image types or its own
function LibraryDownloadDefaults({ mainItemTypes }: { mainItemTypes: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS[] }) {
  const libraryDownloadDefaults = useUserPreferencesStore((state) => state.libraryDownloadDefaults);
  const setLibraryDownloadDefaults = useUserPreferencesStore((state) => state.setLibraryDownloadDefaults);
  const statusLibraries = useOnboardingStore((state) => state.status?.libraries);
  const configLibraries = useOnboardingStore((state) => state.status?.current_setup?.media_server?.libraries);

  // The libraries with their types once they're loaded, then any others in the config or with their own image types
  const libraries = React.useMemo(() => {
    const list: { title: string; type?: string }[] = (statusLibraries ?? []).map((library) => ({
      title: library.title,
      type: library.type,
    }));
    const extra = [
      ...(configLibraries ?? []).map((library) => library.title),
      ...Object.keys(libraryDownloadDefaults ?? {}),
    ];
    for (const title of extra) {
      if (title && !list.some((library) => library.title === title)) list.push({ title });
    }
    return list.sort((a, b) => a.title.localeCompare(b.title));
  }, [statusLibraries, configLibraries, libraryDownloadDefaults]);

  if (libraries.length === 0) {
    return <p className="text-sm text-muted-foreground">No libraries yet.</p>;
  }

  return (
    <ul className="divide-y divide-border/50 rounded-lg ring-1 ring-inset ring-border/60">
      {libraries.map((library) => {
        const own = libraryDownloadDefaults?.[library.title];
        const options = imageTypesFor(library.type);
        const mainTypes = mainItemTypes.filter((type) => options.some((option) => option.value === type));
        return (
          <LibraryRow
            key={library.title}
            title={library.title}
            type={library.type}
            options={options.map((option) => ({ value: option.value, label: plural(option.label) }))}
            own={own && own.length > 0 ? own : undefined}
            mainSummary={
              options
                .filter((option) => mainTypes.includes(option.value))
                .map((option) => plural(option.label))
                .join(", ") || "Nothing"
            }
            onChange={(types) => setLibraryDownloadDefaults(library.title, types)}
            // Start from the main image types this library can use
            initialTypes={mainTypes.length > 0 ? mainTypes : ["poster"]}
          />
        );
      })}
    </ul>
  );
}

function LibraryRow({
  title,
  type,
  options,
  own,
  mainSummary,
  initialTypes,
  onChange,
}: {
  title: string;
  type?: string;
  options: { value: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS; label: string }[];
  own?: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS[];
  mainSummary: string;
  initialTypes: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS[];
  onChange: (types: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS[] | null) => void;
}) {
  const id = React.useId();
  const Icon = type === "movie" ? Film : type === "show" ? Tv : Library;

  return (
    <li className="space-y-3 px-3 py-3">
      <div className="flex items-center gap-3">
        <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-muted/60 text-muted-foreground">
          <Icon className="h-3.5 w-3.5" />
        </span>
        <div className="min-w-0 flex-1">
          <label htmlFor={id} className="block cursor-pointer truncate text-sm font-medium">
            {title}
          </label>
          <p className="truncate text-xs text-muted-foreground">
            {own ? "Its own image types" : `Main image types: ${mainSummary}`}
          </p>
        </div>
        <span className="hidden text-xs text-muted-foreground sm:inline">Own types</span>
        <Switch
          id={id}
          checked={!!own}
          onCheckedChange={(checked) => onChange(checked ? initialTypes : null)}
          className="cursor-pointer"
          aria-label={`'${title}' has its own image types`}
        />
      </div>
      {own && (
        <div className="sm:pl-10">
          <ToggleChips
            options={options}
            values={own}
            onChange={(types) => onChange(types as TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS[])}
            minSelected={1}
          />
        </div>
      )}
    </li>
  );
}
