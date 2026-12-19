package tofa

import (
	"aura/config"
	"aura/logging"
	"context"
	"time"
)

type Tofa struct {
	Config config.Config_MediaServer
}

// GetAdminUser returns nothing, as a Tofa API key acts as the admin who made it
func (t *Tofa) GetAdminUser(ctx context.Context, msConfig config.Config_MediaServer) (userID string, Err logging.LogErrorInfo) {
	return "", logging.LogErrorInfo{}
}

type TofaErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Code    string `json:"code"`
}

type TofaSystemInfo struct {
	Version      string   `json:"version"`
	APIVersion   int      `json:"api_version"`
	Capabilities []string `json:"capabilities"`
}

type TofaLibrary struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	MediaType string   `json:"media_type"` // movie, tv, other or mixed
	Paths     []string `json:"paths"`
}

type TofaMediaPage struct {
	Items      []TofaMediaSummary `json:"items"`
	Page       int                `json:"page"`
	PerPage    int                `json:"per_page"`
	Total      int                `json:"total"`
	TotalPages int                `json:"total_pages"`
}

type TofaMediaSummary struct {
	ID          string `json:"id"`
	LibraryID   string `json:"library_id"`
	MediaType   string `json:"media_type"` // movie or tv
	Title       string `json:"title"`
	ReleaseDate string `json:"release_date"`
	TMDB_ID     int    `json:"tmdb_id"`
}

type TofaMedia struct {
	ID                  string           `json:"id"`
	LibraryID           string           `json:"library_id"`
	MediaType           string           `json:"media_type"`
	Title               string           `json:"title"`
	Overview            string           `json:"overview"`
	ReleaseDate         string           `json:"release_date"`
	ContentRating       string           `json:"content_rating"`
	Edition             string           `json:"edition"`
	TMDB_ID             int              `json:"tmdb_id"`
	IMDB_ID             string           `json:"imdb_id"`
	IMDBRating          float64          `json:"imdb_rating"`
	RottenTomatoesScore int              `json:"rotten_tomatoes_score"`
	PosterPath          string           `json:"poster_path"`
	BackdropPath        string           `json:"backdrop_path"`
	LogoPath            string           `json:"logo_path"`
	AddedAt             time.Time        `json:"added_at"`
	UpdatedAt           time.Time        `json:"updated_at"`
	ProviderIDs         []TofaProviderID `json:"provider_ids"`
	Files               []TofaMediaFile  `json:"files"`
	Seasons             []TofaSeason     `json:"seasons"`
	TMDBCollectionID    int              `json:"tmdb_collection_id"`
}

type TofaProviderID struct {
	Provider   string `json:"provider"`
	ProviderID string `json:"provider_id"`
}

type TofaMediaFile struct {
	ID         string `json:"id"`
	EpisodeID  string `json:"episode_id"`
	FilePath   string `json:"file_path"`
	FileSize   int64  `json:"file_size"`
	DurationMS int64  `json:"duration_ms"`
}

type TofaSeason struct {
	ID           string        `json:"id"`
	SeasonNumber int           `json:"season_number"`
	Title        string        `json:"title"`
	PosterPath   string        `json:"poster_path"`
	Episodes     []TofaEpisode `json:"episodes"`
}

type TofaEpisode struct {
	ID            string          `json:"id"`
	EpisodeNumber int             `json:"episode_number"`
	Title         string          `json:"title"`
	StillPath     string          `json:"still_path"`
	Files         []TofaMediaFile `json:"files"`
}

type TofaByTMDBResponse struct {
	MediaID string `json:"media_id"`
}

type TofaCollectionsResponse struct {
	Collections []TofaCollectionSummary `json:"collections"`
}

type TofaCollectionSummary struct {
	ID               string `json:"id"`
	Kind             string `json:"kind"`
	Name             string `json:"name"`
	TMDBCollectionID int    `json:"tmdb_collection_id"`
	PosterURL        string `json:"poster_url"`
	BackdropURL      string `json:"backdrop_url"`
	ItemCount        int    `json:"item_count"`
}

type TofaCollection struct {
	TofaCollectionSummary
	Overview string               `json:"overview"`
	Items    []TofaCollectionItem `json:"items"`
}

type TofaCollectionItem struct {
	TMDB_ID      int    `json:"tmdb_id"`
	Type         string `json:"type"`
	Title        string `json:"title"`
	InLibrary    bool   `json:"in_library"`
	LocalMediaID string `json:"local_media_id"`
}

type TofaArtworkUploadResponse struct {
	Status   string `json:"status"`
	Path     string `json:"path"`
	Replaced int    `json:"replaced"`
}
