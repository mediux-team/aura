import type { DBSavedSet, MediaItem, SelectedTypes } from "@/types/media-and-posters/media-item-and-library";

export function upsertSavedSets(
  mediaItem: MediaItem,
  setID: string,
  setCreator: string,
  selectedTypes: SelectedTypes,
  imageTypes?: string[] // The types the set has an image of, when known
): MediaItem {
  const currentSets: DBSavedSet[] = mediaItem.db_saved_sets ?? [];
  const otherSets = currentSets.filter((s) => String(s.id) !== String(setID));
  const types = Object.keys(selectedTypes) as (keyof SelectedTypes)[];
  const nextSets: DBSavedSet[] = [
    // The other sets lose a type when either set has an image of it, a type no set has yet stays on both
    ...otherSets.map((s) => {
      if (!imageTypes) return s;
      const lost = types.filter(
        (type) =>
          selectedTypes[type] &&
          s.selected_types?.[type] &&
          (imageTypes.includes(type) || !!s.image_types?.includes(type))
      );
      if (lost.length === 0) return s;
      return {
        ...s,
        selected_types: { ...s.selected_types, ...Object.fromEntries(lost.map((type) => [type, false])) },
      };
    }),
    { id: setID, creator: setCreator, selected_types: selectedTypes, image_types: imageTypes },
  ];

  return { ...mediaItem, db_saved_sets: nextSets };
}

export function removeSavedSet(mediaItem: MediaItem, setID: string): MediaItem {
  const currentSets: DBSavedSet[] = mediaItem.db_saved_sets ?? [];
  const nextSets: DBSavedSet[] = currentSets.filter((s) => String(s.id) !== String(setID));
  return { ...mediaItem, db_saved_sets: nextSets };
}
