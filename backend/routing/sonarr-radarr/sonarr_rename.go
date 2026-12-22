package routes_sonarr_radarr

import (
	"aura/logging"
	"aura/models"
	"context"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Episode numbers in a file name, like S01E02 or S01E02-E03
var (
	fileEpisodesRegex = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])S(\d{1,4})((?:-?E\d{1,4})+)`)
	episodeRegex      = regexp.MustCompile(`(?i)E(\d{1,4})`)
)

// slashPath is the path with forward slashes, as Sonarr on Windows sends backslashes
func slashPath(filePath string) string {
	return strings.ReplaceAll(filePath, `\`, "/")
}

// matchRenamedFiles finds the renamed files' episodes on the media server. missing is the files it doesn't have.
// Sonarr and the media server can have different folders, so only the path inside the show's folder is compared.
func matchRenamedFiles(item models.MediaItem, files []SonarrFile) (episodes []SonarrEpisode, missing []SonarrFile) {
	for _, file := range files {
		name := slashPath(file.RelativePath)
		if name == "" {
			name = path.Base(slashPath(file.Path))
		}
		found := false
		if item.Series != nil {
			for _, season := range item.Series.Seasons {
				for _, episode := range season.Episodes {
					if strings.HasSuffix("/"+slashPath(episode.File.Path), "/"+name) {
						episodes = append(episodes, SonarrEpisode{SeasonNumber: episode.SeasonNumber, EpisodeNumber: episode.EpisodeNumber})
						found = true
					}
				}
			}
		}
		if !found {
			missing = append(missing, file)
		}
	}
	return episodes, missing
}

// fileNameEpisodes reads the episodes from a file name, none when it doesn't have them like S01E02
func fileNameEpisodes(file SonarrFile) (episodes []SonarrEpisode) {
	name := file.RelativePath
	if name == "" {
		name = file.Path
	}
	for _, match := range fileEpisodesRegex.FindAllStringSubmatch(path.Base(slashPath(name)), -1) {
		season, _ := strconv.Atoi(match[1])
		for _, number := range episodeRegex.FindAllStringSubmatch(match[2], -1) {
			episode, _ := strconv.Atoi(number[1])
			episodes = append(episodes, SonarrEpisode{SeasonNumber: season, EpisodeNumber: episode})
		}
	}
	return episodes
}

// renamedEpisodes is the episodes of the renamed files, each once. Files missing from the media server use the episodes in their name.
func renamedEpisodes(ctx context.Context, item models.MediaItem, files, missing []SonarrFile) []SonarrEpisode {
	_, logAction := logging.AddSubActionToContext(ctx, "Finding the renamed episodes", logging.LevelDebug)
	defer logAction.Complete()

	found, _ := matchRenamedFiles(item, files)
	for _, file := range missing {
		fromName := fileNameEpisodes(file)
		if len(fromName) == 0 {
			logAction.AppendWarning(file.RelativePath, "Not on the media server, and its name has no episode number")
		}
		found = append(found, fromName...)
	}
	episodes := []SonarrEpisode{}
	for _, episode := range found {
		if !slices.Contains(episodes, episode) {
			episodes = append(episodes, episode)
		}
	}
	logAction.SetOutcomef("%d episodes in %d renamed files, %d files not on the media server", len(episodes), len(files), len(missing))
	return episodes
}
