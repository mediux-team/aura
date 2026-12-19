package plex

import (
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/models"
	"context"
	"fmt"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func (p *Plex) ApplyCollectionImage(ctx context.Context, collectionItem *models.CollectionItem, source *artwork.Image) (Err logging.LogErrorInfo) {
	imageFile := source.File
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Plex: Applying %s Image to Collection '%s' | %s [%s]",
		cases.Title(language.English).String(imageFile.Type), collectionItem.Title, collectionItem.LibraryTitle, collectionItem.RatingKey,
	), logging.LevelDebug)
	defer logAction.Complete()

	return p.applyArtwork(ctx, collectionItem.RatingKey, source)
}
