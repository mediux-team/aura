package localimage

import (
	"aura/logging"
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// imageExtensions are the extensions an older copy of a saved image can have
var imageExtensions = []string{".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".svg"}

// auraTag is the line aura adds to the end of every image it saves, AURA in older versions
var auraTag = regexp.MustCompile(`\n(?:aura|AURA):(\d{8}T\d{6}\.\d{9}Z):[0-9a-f]{12}$`)

const auraTagTime = "20060102T150405.000000000Z"

// Replaced in tests
var runInBackground = func(fn func()) { go fn() }

// savedAt is when aura saved the image, from the tag at its end. found is false for a file aura didn't save.
func savedAt(filePath string) (at time.Time, found bool) {
	info, err := os.Lstat(filePath)
	if err != nil || !info.Mode().IsRegular() {
		return time.Time{}, false
	}
	f, err := os.Open(filePath)
	if err != nil {
		return time.Time{}, false
	}
	defer f.Close()

	// The tag is in the last 64 bytes
	start := max(info.Size()-64, 0)
	tail := make([]byte, info.Size()-start)
	if _, err := f.ReadAt(tail, start); err != nil && err != io.EOF {
		return time.Time{}, false
	}
	if strings.EqualFold(path.Ext(filePath), ".svg") {
		tail = bytes.TrimSuffix(tail, []byte("-->"))
	}
	match := auraTag.FindSubmatch(tail)
	if match == nil {
		return time.Time{}, false
	}
	at, err = time.Parse(auraTagTime, string(match[1]))
	return at, err == nil
}

// PictureHash is the SHA-1 of an image file without aura's tag, so a copy aura saved has the same one as the image it applied
func PictureHash(data []byte) string {
	hash := sha1.Sum(withoutTag(data))
	return hex.EncodeToString(hash[:])
}

// PictureEndSize is how much of the end of an image file PictureID needs, with room for aura's tag
const PictureEndSize = pictureIDSize + 64

const pictureIDSize = 4096

// PictureID tells pictures apart by the end of the file and its size, so the whole file isn't needed. aura's tag isn't counted.
func PictureID(end []byte, fileSize int64) string {
	picture := withoutTag(end)
	fileSize -= int64(len(end) - len(picture))
	hash := sha1.Sum(picture[max(len(picture)-pictureIDSize, 0):])
	return fmt.Sprintf("%d-%x", fileSize, hash[:10])
}

// withoutTag is an image file, or the end of it, without the tag aura adds
func withoutTag(data []byte) []byte {
	picture := data
	comment := bytes.HasSuffix(picture, []byte("-->"))
	if comment {
		picture = bytes.TrimSuffix(picture, []byte("-->"))
	}
	// The tag is in the last 64 bytes
	start := max(len(picture)-64, 0)
	at := auraTag.FindIndex(picture[start:])
	if at == nil {
		return data
	}
	picture = picture[:start+at[0]]
	if comment {
		picture = bytes.TrimSuffix(picture, []byte("<!--"))
	}
	return picture
}

// removeOlderCopies removes aura's older copies of a saved image: the same name in the same folder with another image extension.
// Only files with aura's tag saved before this one are removed, never a file aura didn't save.
func removeOlderCopies(savedFilePath string) (removed []string, failed map[string]string) {
	newAt, found := savedAt(savedFilePath)
	if !found {
		return nil, nil
	}
	folder, savedName := path.Dir(savedFilePath), path.Base(savedFilePath)
	stem := strings.TrimSuffix(savedName, path.Ext(savedName))
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, nil
	}
	for _, entry := range entries {
		name := entry.Name()
		ext := path.Ext(name)
		if name == savedName || strings.TrimSuffix(name, ext) != stem || !slices.Contains(imageExtensions, strings.ToLower(ext)) {
			continue
		}
		olderPath := path.Join(folder, name)
		at, found := savedAt(olderPath)
		if !found || !at.Before(newAt) {
			continue
		}
		if err := os.Remove(olderPath); err != nil {
			if failed == nil {
				failed = map[string]string{}
			}
			failed[olderPath] = err.Error()
			continue
		}
		removed = append(removed, olderPath)
	}
	return removed, failed
}

// removeOldTitlecards removes aura's titlecards for the episode file a titlecard just saved replaced, from the titlecard's folder.
// The episode file the titlecard was saved for must be in the episode folder, so a folder aura can't see removes nothing.
func removeOldTitlecards(savedFilePath string, titlecard titlecardName, episodeStem string) (removed []string, failed map[string]string) {
	newAt, found := savedAt(savedFilePath)
	if !found {
		return nil, nil
	}
	stems, found := episodeFiles(titlecard.EpisodeFolder)
	episode, hasEpisode := episodeIn(episodeStem)
	if !found || !hasEpisode || !slices.Contains(stems, episodeStem) {
		return nil, nil
	}
	folder, savedName := path.Dir(savedFilePath), path.Base(savedFilePath)
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, nil
	}
	for _, entry := range entries {
		name := entry.Name()
		// Only the saved titlecard's episode, the others are removed when theirs are saved
		replacement := titlecard.replacedBy(name, stems)
		if name == savedName || replacement == "" {
			continue
		}
		if other, _ := episodeIn(replacement); other != episode {
			continue
		}
		oldPath := path.Join(folder, name)
		if at, found := savedAt(oldPath); !found || !at.Before(newAt) {
			continue
		}
		if err := os.Remove(oldPath); err != nil {
			if failed == nil {
				failed = map[string]string{}
			}
			failed[oldPath] = err.Error()
			continue
		}
		removed = append(removed, oldPath)
	}
	return removed, failed
}

// cleanUpInBackground removes aura's older copies of a saved image without holding up the save, and logs what it removed.
// For a titlecard named from its episode file, titlecards for a replaced episode file are removed too.
func cleanUpInBackground(savedFilePath string, titlecard *titlecardName, episodeStem string) {
	runInBackground(func() {
		removed, failed := removeOlderCopies(savedFilePath)
		if titlecard != nil {
			oldRemoved, oldFailed := removeOldTitlecards(savedFilePath, *titlecard, episodeStem)
			removed = append(removed, oldRemoved...)
			for oldPath, err := range oldFailed {
				if failed == nil {
					failed = map[string]string{}
				}
				failed[oldPath] = err
			}
		}
		if len(removed) == 0 && len(failed) == 0 {
			return
		}
		lines := make([]string, 0, len(removed))
		for _, removedPath := range removed {
			lines = append(lines, removedPath+", replaced by "+path.Base(savedFilePath))
		}
		logRemovedImages("Remove Older Copies of a Saved Image", countImages(len(removed), "removed"), lines, nil, failed)
	})
}

// logRemovedImages writes a run with a line for each image removed, kept or that couldn't be removed
func logRemovedImages(name, outcome string, removed []string, kept, failed map[string]string) {
	ld := logging.NewLogData(name)
	run := ld.AddAction(name, logging.LevelInfo)
	for _, line := range removed {
		run.AddSubAction("Removed", logging.LevelInfo).Done(line)
	}
	for _, keptPath := range slices.Sorted(maps.Keys(kept)) {
		run.AddSubAction("Kept", logging.LevelInfo).Done(keptPath + ", " + kept[keptPath])
	}
	for _, failedPath := range slices.Sorted(maps.Keys(failed)) {
		step := run.AddSubAction("Couldn't Remove", logging.LevelWarn)
		step.AppendWarning("error", failed[failedPath])
		step.Done(failedPath)
	}
	run.Done(outcome)
	ld.Log()
}

// countImages is a count of images, like "1 image removed" or "3 images removed"
func countImages(count int, did string) string {
	if count == 1 {
		return "1 image " + did
	}
	return fmt.Sprintf("%d images %s", count, did)
}
