package localimage

import (
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// videoExtensions are the extensions of episode files
var videoExtensions = []string{".mkv", ".mp4", ".m4v", ".avi", ".mov", ".ts", ".m2ts", ".wmv", ".webm", ".mpg", ".mpeg", ".iso", ".strm"}

// The season and episode in a file name, like S01E05
var episodeNumbers = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s(\d{1,4})e(\d{1,4})`)

// episodeFileName is the marker for {{EpisodeFileName}} when finding a titlecard name's parts
const episodeFileName = "\x00"

// titlecardName is how a titlecard is named from its episode file: prefix, the episode file's name, then suffix
type titlecardName struct {
	Prefix string
	Suffix string
	// The folder of the episode files, which is the titlecard's folder unless images are saved to a Path
	EpisodeFolder string
}

// newTitlecardName splits a titlecard path made with the episode file name marker into its name parts.
// found is false when the name doesn't come from the episode file, or the episode file name is in a folder name.
func newTitlecardName(markedPath, titlecardFolder, episodeFolder string) (name titlecardName, found bool) {
	if path.Dir(markedPath) != titlecardFolder {
		return titlecardName{}, false
	}
	base := path.Base(markedPath)
	base = strings.TrimSuffix(base, path.Ext(base))
	prefix, suffix, found := strings.Cut(base, episodeFileName)
	if !found || strings.Contains(suffix, episodeFileName) {
		return titlecardName{}, false
	}
	return titlecardName{Prefix: prefix, Suffix: suffix, EpisodeFolder: episodeFolder}, true
}

// episodeFile is a season and episode number
type episodeFile struct {
	season, episode int
}

// episodeIn is the season and episode in a file name
func episodeIn(name string) (episodeFile, bool) {
	match := episodeNumbers.FindStringSubmatch(name)
	if match == nil {
		return episodeFile{}, false
	}
	season, _ := strconv.Atoi(match[1])
	episode, _ := strconv.Atoi(match[2])
	return episodeFile{season, episode}, true
}

// episodeFiles are the names of the episode files in a folder, without their extensions.
// found is false when the folder can't be read, like when it's a media server path aura can't see.
func episodeFiles(folder string) (stems []string, found bool) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, false
	}
	for _, entry := range entries {
		ext := path.Ext(entry.Name())
		if entry.Type().IsRegular() && slices.Contains(videoExtensions, strings.ToLower(ext)) {
			stems = append(stems, strings.TrimSuffix(entry.Name(), ext))
		}
	}
	return stems, true
}

// replacedBy is the episode file that replaced the one an image file is the titlecard of.
// It's empty unless the name fits the titlecard name, its episode file is gone, and another episode file has the same season and episode.
func (t titlecardName) replacedBy(imageName string, episodeStems []string) string {
	ext := path.Ext(imageName)
	if !slices.Contains(imageExtensions, strings.ToLower(ext)) {
		return ""
	}
	base := strings.TrimSuffix(imageName, ext)
	if len(base) <= len(t.Prefix)+len(t.Suffix) || !strings.HasPrefix(base, t.Prefix) || !strings.HasSuffix(base, t.Suffix) {
		return ""
	}
	oldStem := base[len(t.Prefix) : len(base)-len(t.Suffix)]
	episode, found := episodeIn(oldStem)
	if !found || slices.Contains(episodeStems, oldStem) {
		return ""
	}
	for _, stem := range episodeStems {
		if other, found := episodeIn(stem); found && other == episode {
			return stem
		}
	}
	return ""
}
