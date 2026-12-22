package database

import (
	"aura/logging"
	"aura/models"
	"context"
	"database/sql"
	"fmt"
)

// Match models.ImageIsSelected against the saved library and edition. ImageFiles can
// include art for seasons and episodes the user hasn't added yet. A titlecard with
// a missing number matches any episode with the other number, as in itemHasEpisode.
const savedImageAvailable = `(
    im.image_type NOT IN ('season_poster', 'season_backdrop', 'titlecard')
    OR EXISTS (
        SELECT 1 FROM MediaItems mi
        JOIN Series sr ON sr.media_item_id = mi.id
        JOIN Seasons sn ON sn.series_id = sr.id
        WHERE mi.tmdb_id = si.tmdb_id AND mi.library_title = si.library_title AND mi.edition = si.edition
          AND (sn.season_number = im.image_season_number OR (im.image_type = 'titlecard' AND im.image_season_number IS NULL))
          AND (im.image_type != 'titlecard' OR EXISTS (
              SELECT 1 FROM Episodes ep WHERE ep.season_id = sn.id
              AND (ep.episode_number = im.image_episode_number OR im.image_episode_number IS NULL)
          ))
    )
)`

const savedImageTypes = `(SELECT GROUP_CONCAT(DISTINCT im.image_type) FROM ImageFiles im
    WHERE im.poster_set_id = si.poster_set_id AND im.item_tmdb_id = si.tmdb_id AND ` + savedImageAvailable + `)`

// Whether the saved item has the image's type selected
const savedImageSelected = `CASE im.image_type
    WHEN 'poster' THEN si.poster_selected
    WHEN 'backdrop' THEN si.backdrop_selected
    WHEN 'logo' THEN si.logo_selected
    WHEN 'square_art' THEN si.square_art_selected
    WHEN 'thumb' THEN si.thumb_selected
    WHEN 'season_poster' THEN si.season_poster_selected
    WHEN 'season_backdrop' THEN si.season_backdrop_selected
    WHEN 'titlecard' THEN si.titlecard_selected
    ELSE 0
END = 1`

// The SavedItems column for each selected image type
var selectedTypeColumns = map[string]string{
	"poster":          "poster_selected",
	"backdrop":        "backdrop_selected",
	"logo":            "logo_selected",
	"square_art":      "square_art_selected",
	"thumb":           "thumb_selected",
	"season_poster":   "season_poster_selected",
	"season_backdrop": "season_backdrop_selected",
	"titlecard":       "titlecard_selected",
}

// typeOwners is the set that keeps each type, the others lose it. A set with an image of the type keeps it, the last one if
// several do. A type no set has an image of yet stays on every set that selects it, so the first to get one keeps it.
// Run it after the sets and their images are saved.
func typeOwners(ctx context.Context, tx *sql.Tx, item models.DBSavedItem) (map[string]string, logging.LogErrorInfo) {
	owners := map[string]string{}
	selectedBy := map[string]string{}
	for _, ps := range item.PosterSets {
		if ps.ToDelete {
			continue
		}
		withImages := models.TypesWithImages(item.MediaItem, ps.Images)
		for _, imageType := range ps.SelectedTypes.Names() {
			selectedBy[imageType] = ps.ID
			if withImages.Has(imageType) {
				owners[imageType] = ps.ID
			}
		}
	}

	// A set that has no image of the type yet still takes it from a saved set that has one, as it did before
	for imageType, setID := range selectedBy {
		if _, ok := owners[imageType]; ok {
			continue
		}
		taken, Err := anotherSetHasImageOfType(ctx, tx, item.MediaItem, imageType, setID)
		if Err.Message != "" {
			return nil, Err
		}
		if taken {
			owners[imageType] = setID
		}
	}
	return owners, logging.LogErrorInfo{}
}

// anotherSetHasImageOfType is whether a saved set of the item other than setID has the type selected and an image of it
func anotherSetHasImageOfType(ctx context.Context, tx *sql.Tx, item models.MediaItem, imageType, setID string) (bool, logging.LogErrorInfo) {
	column, ok := selectedTypeColumns[imageType]
	if !ok {
		return false, logging.LogErrorInfo{}
	}
	q := fmt.Sprintf(`
SELECT 1
FROM SavedItems si
JOIN PosterSets ps ON ps.id = si.poster_set_id
JOIN ImageFiles im ON im.poster_set_id = si.poster_set_id AND im.item_tmdb_id = si.tmdb_id AND im.image_type = ?
WHERE si.tmdb_id = ? AND si.library_title = ? AND si.edition = ? AND si.%s = 1 AND ps.set_id != ?
  AND `+savedImageAvailable+`
LIMIT 1;`, column)
	var found int
	err := tx.QueryRowContext(ctx, q, imageType, item.TMDB_ID, item.LibraryTitle, item.Edition, setID).Scan(&found)
	if err == sql.ErrNoRows {
		return false, logging.LogErrorInfo{}
	}
	if err != nil {
		return false, logging.LogErrorInfo{Message: "DB: check which set has an image of the type failed", Detail: map[string]any{"error": err.Error(), "type": imageType}}
	}
	return true, logging.LogErrorInfo{}
}
