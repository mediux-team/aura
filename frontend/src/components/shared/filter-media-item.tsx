import { pluralImageType } from "@/helper/format-image-type";

import { Link } from "react-router";

import {
  type ActiveFilter,
  CheckList,
  FilterPanel,
  FilterSection,
  SectionAction,
  SwitchRow,
  ToggleChips,
} from "@/components/shared/filter-panel";
import { MediuxLink } from "@/components/shared/mediux-link";

import { useHasCollections } from "@/lib/stores/global-store-onboarding";
import { useDownloadDefaults, useUserPreferencesStore } from "@/lib/stores/global-user-preferences";

import {
  DOWNLOAD_DEFAULT_TYPE_OPTIONS,
  DOWNLOAD_IMAGE_TYPE_OPTIONS,
  type TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS,
} from "@/types/ui-options";

type MediaItemFilterProps = {
  hiddenCount: number;
  showHiddenCreators: boolean;
  handleShowHiddenCreators: (val: boolean) => void;
  hasTitlecards: boolean;
  showOnlyTitlecardSets: boolean;
  handleShowSetsWithTitlecardsOnly: (val: boolean) => void;
  filterByLanguage: string[];
  setFilterByLanguage: (languages: string[]) => void;
  imageType: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS | ""; // Only the sets with an image of this type
  setImageType: (type: TYPE_DOWNLOAD_IMAGE_TYPE_OPTIONS | "") => void;
  libraryTitle?: string; // The item's library, for its Download Defaults
  mediaItemType?: string; // "movie" or "show"
};

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? "" : "s"}`;

// The filters that are on, as chips. Hiding the hidden creators is on unless they're shown.
const useMediaItemActiveFilters = ({
  hiddenCount,
  showHiddenCreators,
  handleShowHiddenCreators,
  hasTitlecards,
  showOnlyTitlecardSets,
  handleShowSetsWithTitlecardsOnly,
  filterByLanguage,
  setFilterByLanguage,
  imageType,
  setImageType,
}: MediaItemFilterProps): { filters: ActiveFilter[]; clearAll: () => void } => {
  const showOnlyDownloadDefaults = useUserPreferencesStore((state) => state.showOnlyDownloadDefaults);
  const setShowOnlyDownloadDefaults = useUserPreferencesStore((state) => state.setShowOnlyDownloadDefaults);
  const languages = filterByLanguage.filter((language) => language !== "");

  const hidingCreators = !showHiddenCreators && hiddenCount > 0;
  const titlecardsOnly = showOnlyTitlecardSets && hasTitlecards;

  return {
    filters: [
      ...(hidingCreators
        ? [
            {
              key: "hidden-creators",
              label: `Hiding ${plural(hiddenCount, "creator")}`,
              onRemove: () => handleShowHiddenCreators(true),
            },
          ]
        : []),
      ...(imageType
        ? [
            {
              key: "image-type",
              label: `With ${pluralImageType(DOWNLOAD_IMAGE_TYPE_OPTIONS.find((o) => o.value === imageType)?.label ?? imageType)}`,
              onRemove: () => setImageType(""),
            },
          ]
        : []),
      ...(titlecardsOnly
        ? [
            {
              key: "titlecards",
              label: "Titlecard sets only",
              onRemove: () => handleShowSetsWithTitlecardsOnly(false),
            },
          ]
        : []),
      ...(showOnlyDownloadDefaults
        ? [
            {
              key: "download-defaults",
              label: "Default image types only",
              onRemove: () => setShowOnlyDownloadDefaults(false),
            },
          ]
        : []),
      ...(languages.length > 0
        ? [
            {
              key: "languages",
              label: languages.length <= 2 ? languages.join(", ") : plural(languages.length, "language"),
              onRemove: () => setFilterByLanguage([""]),
            },
          ]
        : []),
    ],
    clearAll: () => {
      if (hidingCreators) handleShowHiddenCreators(true);
      if (titlecardsOnly) handleShowSetsWithTitlecardsOnly(false);
      setImageType("");
      setShowOnlyDownloadDefaults(false);
      setFilterByLanguage([""]);
    },
  };
};

// Also in Settings, under User Preferences
function SettingsNote() {
  return (
    <>
      Also in{" "}
      <Link to="/settings#preferences-section" className="underline underline-offset-2 hover:text-foreground">
        Settings · User Preferences
      </Link>
      , and used everywhere.
    </>
  );
}

export function MediaItemFilter(props: MediaItemFilterProps) {
  const {
    hiddenCount,
    showHiddenCreators,
    handleShowHiddenCreators,
    hasTitlecards,
    showOnlyTitlecardSets,
    handleShowSetsWithTitlecardsOnly,
    filterByLanguage,
    setFilterByLanguage,
    libraryTitle,
    mediaItemType,
  } = props;
  const { filters, clearAll } = useMediaItemActiveFilters(props);

  // The collection image types only apply to media server collections
  const hasCollections = useHasCollections();
  const {
    types: downloadDefaultsTypes,
    setTypes: setDownloadDefaultsTypes,
    hasOwn: libraryHasOwnDefaults,
  } = useDownloadDefaults(libraryTitle);
  const showOnlyDownloadDefaults = useUserPreferencesStore((state) => state.showOnlyDownloadDefaults);
  const setShowOnlyDownloadDefaults = useUserPreferencesStore((state) => state.setShowOnlyDownloadDefaults);
  const showDateModified = useUserPreferencesStore((state) => state.showDateModified);
  const setShowDateModified = useUserPreferencesStore((state) => state.setShowDateModified);
  const showImageName = useUserPreferencesStore((state) => state.showImageName);
  const setShowImageName = useUserPreferencesStore((state) => state.setShowImageName);
  const defaultAddToDBOnly = useUserPreferencesStore((state) => state.defaultAddToDBOnly);
  const setDefaultAddToDBOnly = useUserPreferencesStore((state) => state.setDefaultAddToDBOnly);
  const defaultAutoAddNewCollectionItems = useUserPreferencesStore((state) => state.defaultAutoAddNewCollectionItems);
  const setDefaultAutoAddNewCollectionItems = useUserPreferencesStore(
    (state) => state.setDefaultAutoAddNewCollectionItems
  );
  const defaultAutoUpgrade = useUserPreferencesStore((state) => state.defaultAutoUpgrade);
  const setDefaultAutoUpgrade = useUserPreferencesStore((state) => state.setDefaultAutoUpgrade);

  const languages = filterByLanguage.filter((language) => language !== "");
  const showTitlecardFilter =
    hasTitlecards && (!showOnlyDownloadDefaults || downloadDefaultsTypes.includes("titlecard"));

  return (
    <FilterPanel
      title="Preferences & Filters"
      description="Filters change what this page shows. Preferences are used everywhere."
      triggerLabel="Preferences & Filters"
      triggerClassName="[&>span:nth-child(2)]:max-sm:sr-only max-sm:px-2.5"
      activeFilters={filters}
      onClearAll={clearAll}
      onReset={clearAll}
      resetLabel="Clear filters"
    >
      <FilterSection title="Filters">
        <div className="divide-y divide-border/40">
          {hiddenCount > 0 && (
            <SwitchRow
              label="Show hidden creators"
              description={
                <>
                  Sets and images from {plural(hiddenCount, "creator")} you've hidden on <MediuxLink />.
                </>
              }
              checked={showHiddenCreators}
              onCheckedChange={handleShowHiddenCreators}
            />
          )}
          {showTitlecardFilter && (
            <SwitchRow
              label="Only sets with titlecards"
              checked={showOnlyTitlecardSets}
              onCheckedChange={handleShowSetsWithTitlecardsOnly}
            />
          )}
          <SwitchRow
            label="Only my default image types"
            description="Hide sets without any of the image types picked below. Used everywhere."
            checked={showOnlyDownloadDefaults}
            onCheckedChange={setShowOnlyDownloadDefaults}
          />
        </div>
      </FilterSection>

      <FilterSection
        title={languages.length > 0 ? `Languages · ${languages.length}` : "Languages"}
        action={
          languages.length > 0 && <SectionAction onClick={() => setFilterByLanguage([""])}>Show all</SectionAction>
        }
        hint={languages.length === 0 ? "Showing every language." : undefined}
      >
        <CheckList
          options={languageOptions.map((language) => ({ value: language, label: language }))}
          selected={languages}
          onChange={(selected) => setFilterByLanguage(selected.length > 0 ? selected : [""])}
          searchPlaceholder="Search languages"
          sortSelectedFirst
        />
      </FilterSection>

      <FilterSection title="Download defaults" hint={<SettingsNote />}>
        <p className="mb-2.5 text-xs text-muted-foreground">
          {libraryHasOwnDefaults
            ? `Image types ticked for each download in ${libraryTitle}, which has its own.`
            : "Image types ticked for each download."}
        </p>
        <ToggleChips
          options={DOWNLOAD_DEFAULT_TYPE_OPTIONS.filter(
            (option) =>
              (hasCollections || !option.value.startsWith("collection_")) &&
              // A movie only has posters, backdrops, logos, square art and thumbs, and collection images
              (mediaItemType !== "movie" ||
                ["poster", "backdrop", "logo", "square_art", "thumb"].includes(option.value) ||
                option.value.startsWith("collection_")) &&
              // Collections are only for movies
              (mediaItemType !== "show" || !option.value.startsWith("collection_"))
          ).map((option) => ({ value: option.value, label: pluralImageType(option.label) }))}
          values={downloadDefaultsTypes}
          onChange={setDownloadDefaultsTypes}
          minSelected={1}
        />
        <div className="mt-4 divide-y divide-border/40">
          <SwitchRow
            label="Add to database only"
            description="Save the sets without downloading any images."
            checked={defaultAddToDBOnly}
            onCheckedChange={setDefaultAddToDBOnly}
          />
          <SwitchRow
            label="Auto add new collection items"
            description="Movies added to a collection later get their images from the set."
            checked={defaultAutoAddNewCollectionItems}
            onCheckedChange={setDefaultAutoAddNewCollectionItems}
          />
          <SwitchRow
            label="Auto upgrade"
            description="A higher ranked favorite creator can replace the set's images later."
            checked={defaultAutoUpgrade}
            onCheckedChange={setDefaultAutoUpgrade}
          />
        </div>
      </FilterSection>

      <FilterSection title="Display">
        <SwitchRow
          label="Show date modified"
          description={
            <>
              When each image last changed on <MediuxLink />, under the image.
            </>
          }
          checked={showDateModified}
          onCheckedChange={setShowDateModified}
        />
        <SwitchRow
          label="Show image name"
          description="What each image is, like Alien · Poster, under the image."
          checked={showImageName}
          onCheckedChange={setShowImageName}
        />
      </FilterSection>
    </FilterPanel>
  );
}

const languageOptions = [
  "English",
  "Afar",
  "Abkhazian",
  "Avestan",
  "Afrikaans",
  "Akan",
  "Amharic",
  "Aragonese",
  "Arabic",
  "Assamese",
  "Avaric",
  "Aymara",
  "Azerbaijani",
  "Bashkir",
  "Belarusian",
  "Bulgarian",
  "Bislama",
  "Bambara",
  "Bengali",
  "Tibetan",
  "Breton",
  "Bosnian",
  "Catalan",
  "Chechen",
  "Chamorro",
  "Cantonese",
  "Corsican",
  "Cree",
  "Czech",
  "Old Church Slavonic",
  "Chuvash",
  "Welsh",
  "Danish",
  "German",
  "Divehi",
  "Dzongkha",
  "Ewe",
  "Greek",
  "Esperanto",
  "Spanish",
  "Estonian",
  "Basque",
  "Persian",
  "Fulah",
  "Finnish",
  "Fijian",
  "Faroese",
  "French",
  "Western Frisian",
  "Irish",
  "Scottish Gaelic",
  "Galician",
  "Guarani",
  "Gujarati",
  "Manx",
  "Hausa",
  "Hebrew",
  "Hindi",
  "Hiri Motu",
  "Croatian",
  "Haitian",
  "Hungarian",
  "Armenian",
  "Herero",
  "Interlingua",
  "Indonesian",
  "Interlingue",
  "Igbo",
  "Sichuan Yi",
  "Inupiaq",
  "Ido",
  "Icelandic",
  "Italian",
  "Inuktitut",
  "Japanese",
  "Javanese",
  "Georgian",
  "Kongo",
  "Kikuyu",
  "Kwanyama",
  "Kazakh",
  "Kalaallisut",
  "Khmer",
  "Kannada",
  "Korean",
  "Kanuri",
  "Kashmiri",
  "Kurdish",
  "Komi",
  "Cornish",
  "Kirghiz",
  "Latin",
  "Luxembourgish",
  "Ganda",
  "Limburgish",
  "Lingala",
  "Lao",
  "Lithuanian",
  "Luba-Katanga",
  "Latvian",
  "Malagasy",
  "Marshallese",
  "Maori",
  "Macedonian",
  "Malayalam",
  "Mongolian",
  "Moldavian",
  "Marathi",
  "Malay",
  "Maltese",
  "Burmese",
  "Nauru",
  "Norwegian Bokmål",
  "North Ndebele",
  "Nepali",
  "Ndonga",
  "Dutch",
  "Norwegian Nynorsk",
  "Norwegian",
  "South Ndebele",
  "Navajo",
  "Chichewa",
  "Occitan",
  "Ojibwa",
  "Oromo",
  "Oriya",
  "Ossetian",
  "Panjabi",
  "Pali",
  "Polish",
  "Pashto",
  "Portuguese",
  "Quechua",
  "Romansh",
  "Rundi",
  "Romanian",
  "Russian",
  "Kinyarwanda",
  "Sanskrit",
  "Sardinian",
  "Sindhi",
  "Northern Sami",
  "Sango",
  "Serbo-Croatian",
  "Sinhala",
  "Slovak",
  "Slovenian",
  "Samoan",
  "Shona",
  "Somali",
  "Albanian",
  "Serbian",
  "Swati",
  "Southern Sotho",
  "Sundanese",
  "Swedish",
  "Swahili",
  "Tamil",
  "Telugu",
  "Tajik",
  "Thai",
  "Tigrinya",
  "Turkmen",
  "Tagalog",
  "Tswana",
  "Tonga",
  "Turkish",
  "Tsonga",
  "Tatar",
  "Twi",
  "Tahitian",
  "Uighur",
  "Ukrainian",
  "Urdu",
  "Uzbek",
  "Venda",
  "Vietnamese",
  "Volapük",
  "Walloon",
  "Wolof",
  "Xhosa",
  "No Language / Textless",
  "Yiddish",
  "Yoruba",
  "Zhuang",
  "Chinese",
  "Zulu",
];
