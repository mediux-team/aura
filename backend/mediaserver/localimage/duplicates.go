package localimage

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/tasks"
	"cmp"
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

// Why an image is a duplicate
const (
	ReasonOlderCopy    = "older_copy"    // A newer image with the same name and another file type replaced it
	ReasonOldTitlecard = "old_titlecard" // Its episode file was replaced by one with another name
)

// DuplicateImage is an image aura saved that a newer one replaced
type DuplicateImage struct {
	Path       string `json:"path"`
	Root       string `json:"root"`        // The library, or the first folder in the Path images are saved to
	Folder     string `json:"folder"`      // Its folder in the root, with / between folders, empty for the root itself
	Name       string `json:"name"`        //
	Size       int64  `json:"size"`        // Bytes
	SavedAt    int64  `json:"saved_at"`    // When aura saved it, unix seconds
	Reason     string `json:"reason"`      // older_copy or old_titlecard
	ReplacedBy string `json:"replaced_by"` // The newer image's file name, or the name of the episode file that replaced the titlecard's

	titlecard titlecardName // How an old titlecard is named, with its episode folder
}

// DuplicateImages are the duplicates the last scan found
type DuplicateImages struct {
	ScannedAt      *time.Time       `json:"scanned_at,omitempty"` // When the last scan finished, none before the first
	FoldersScanned int              `json:"folders_scanned"`      //
	Unreadable     []string         `json:"unreadable"`           // Folders to scan that couldn't be read, like a library folder aura can't see
	Images         []DuplicateImage `json:"images"`               // By root, folder and name
	Scan           *tasks.Task      `json:"scan,omitempty"`       // The scan running now
}

// DuplicateScanResult is what a scan found
type DuplicateScanResult struct {
	FoldersScanned int   `json:"folders_scanned"`
	Duplicates     int   `json:"duplicates"`
	Size           int64 `json:"size"` // Bytes the duplicates take
}

// RemoveDuplicatesResult is what removing duplicates did
type RemoveDuplicatesResult struct {
	Removed []string          `json:"removed"`
	Freed   int64             `json:"freed"`   // Bytes
	Skipped map[string]string `json:"skipped"` // Images not removed, with why, like when the newer image is gone
	Failed  map[string]string `json:"failed"`  // Images that couldn't be removed, with the error
}

// The last scan's duplicates, kept until the next scan or a restart
var duplicates struct {
	sync.Mutex
	scannedAt      *time.Time
	foldersScanned int
	unreadable     []string
	images         []DuplicateImage
}

// GetDuplicates returns the duplicates the last scan found that haven't been removed
func GetDuplicates() DuplicateImages {
	duplicates.Lock()
	result := DuplicateImages{ScannedAt: duplicates.scannedAt, FoldersScanned: duplicates.foldersScanned,
		Unreadable: slices.Clone(duplicates.unreadable), Images: slices.Clone(duplicates.images)}
	duplicates.Unlock()
	if result.Unreadable == nil {
		result.Unreadable = []string{}
	}
	if result.Images == nil {
		result.Images = []DuplicateImage{}
	}
	if task, running := tasks.Running(tasks.KindDuplicateImages); running {
		result.Scan = &task
	}
	return result
}

// CancelDuplicateScan stops the running scan. The last scan's duplicates are kept.
func CancelDuplicateScan() (tasks.Task, bool) {
	task, running := tasks.Running(tasks.KindDuplicateImages)
	if !running || !tasks.Cancel(task.ID) {
		return tasks.Task{}, false
	}
	task, _ = tasks.Get(task.ID)
	return task, true
}

// StartDuplicateScan looks for duplicate images as a background task, or returns the scan that's already running.
// The task's result is a DuplicateScanResult, the duplicates are got with GetDuplicates.
func StartDuplicateScan() tasks.Task {
	if task, running := tasks.Running(tasks.KindDuplicateImages); running {
		return task
	}
	return tasks.Start(tasks.KindDuplicateImages, "Find duplicate images", 0, func(task *tasks.Handle) {
		ctx, ld := logging.CreateLoggingContext(task.Context(), "Find Duplicate Images")
		logAction := ld.AddAction("Finding Duplicate Images", logging.LevelInfo)
		defer ld.Log()

		roots := scanRoots()
		found, folders, unreadable, err := scanForDuplicates(ctx, roots, titlecardNameForScan(), func(done int, current string) {
			task.Progress(done, current)
		})
		if errors.Is(err, context.Canceled) {
			logAction.AppendResult("cancelled", true)
			logAction.Complete()
			task.Fail(err)
			return
		}
		result := DuplicateScanResult{FoldersScanned: folders, Duplicates: len(found)}
		for _, image := range found {
			result.Size += image.Size
		}
		now := time.Now()
		duplicates.Lock()
		duplicates.scannedAt, duplicates.foldersScanned, duplicates.unreadable, duplicates.images = &now, folders, unreadable, found
		duplicates.Unlock()

		logAction.AppendResult("folders_scanned", folders)
		logAction.AppendResult("duplicates", len(found))
		if len(unreadable) > 0 {
			logAction.AppendWarning("unreadable", unreadable)
		}
		logAction.Complete()
		task.Finish(result)
	})
}

// scanRoot is a folder the scan looks through
type scanRoot struct {
	Label  string // The library title, empty when images are saved to a Path, where it's the first folder
	Folder string
	Mirror bool // Images saved to a Path, its folders mirror the library folders
	// The library folders, for the episode folders of titlecards saved to a Path
	LibraryPaths []string
}

// scanRoots are the folders images are saved in: the Path when it's set, else the main media server's library folders
func scanRoots() []scanRoot {
	libraryPaths := []string{}
	roots := []scanRoot{}
	for _, section := range cache.LibraryStore.GetAllSectionsSortedByTitle() {
		for _, libraryPath := range section.Paths {
			libraryPath = convertWindowsPathToDockerPath(libraryPath)
			libraryPaths = append(libraryPaths, libraryPath)
			roots = append(roots, scanRoot{Label: section.Title, Folder: libraryPath})
		}
	}
	if savePath := config.Current.Images.SaveImagesLocally.Path; savePath != "" {
		return []scanRoot{{Folder: convertWindowsPathToDockerPath(savePath), Mirror: true, LibraryPaths: libraryPaths}}
	}
	return roots
}

// titlecardNameForScan is how titlecards are named from their episode file, from the titlecard file name.
// found is false when the name doesn't come from the episode file, has other variables, or puts the titlecard in another folder.
func titlecardNameForScan() *titlecardName {
	template := config.Current.Images.SaveImagesLocally.NameTemplates.Titlecard
	if template == "" {
		template = config.DefaultImageNameTemplates().Titlecard
	}
	marked := strings.ReplaceAll(template, "{{EpisodeFileName}}", episodeFileName)
	if strings.Contains(marked, "{{") || strings.ContainsAny(marked, `/\`) {
		return nil
	}
	prefix, suffix, found := strings.Cut(marked, episodeFileName)
	if !found || strings.Contains(suffix, episodeFileName) {
		return nil
	}
	return &titlecardName{Prefix: prefix, Suffix: suffix}
}

// skipFolder says whether the scan leaves a folder out: hidden folders, and ones like Synology's @eaDir and #recycle
func skipFolder(name string) bool {
	return name == "" || strings.ContainsRune(".@#$", rune(name[0]))
}

// scanForDuplicates looks through the roots' folders for duplicate images. Links aren't followed.
func scanForDuplicates(ctx context.Context, roots []scanRoot, titlecard *titlecardName, progress func(done int, current string)) (
	found []DuplicateImage, folders int, unreadable []string, err error) {
	found, unreadable = []DuplicateImage{}, []string{}
	// Each folder once, when a library folder is in another
	scanned := map[string]bool{}
	var walk func(root scanRoot, folder string) error
	walk = func(root scanRoot, folder string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		folder = path.Clean(folder)
		if scanned[folder] {
			return nil
		}
		scanned[folder] = true
		entries, err := os.ReadDir(folder)
		if err != nil {
			if folder == path.Clean(root.Folder) {
				unreadable = append(unreadable, folder)
			}
			return nil
		}
		folders++
		relative := strings.Trim(strings.TrimPrefix(folder, path.Clean(root.Folder)), "/")
		if progress != nil {
			progress(folders, relative)
		}
		found = append(found, duplicatesIn(root, folder, relative, entries, titlecard)...)
		for _, entry := range entries {
			if entry.IsDir() && !skipFolder(entry.Name()) {
				if err := walk(root, path.Join(folder, entry.Name())); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, root := range roots {
		if err := walk(root, root.Folder); err != nil {
			return found, folders, unreadable, err
		}
	}
	slices.SortFunc(found, func(a, b DuplicateImage) int {
		return cmp.Or(strings.Compare(a.Root, b.Root), strings.Compare(a.Folder, b.Folder), strings.Compare(a.Name, b.Name))
	})
	return found, folders, unreadable, nil
}

// taggedImage is an image file aura saved
type taggedImage struct {
	name    string
	size    int64
	savedAt time.Time
}

// duplicatesIn are the duplicate images in one folder
func duplicatesIn(root scanRoot, folder, relative string, entries []os.DirEntry, titlecard *titlecardName) []DuplicateImage {
	images := []taggedImage{}
	for _, entry := range entries {
		ext := path.Ext(entry.Name())
		if !entry.Type().IsRegular() || !slices.Contains(imageExtensions, strings.ToLower(ext)) {
			continue
		}
		at, found := savedAt(path.Join(folder, entry.Name()))
		if !found {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		images = append(images, taggedImage{name: entry.Name(), size: info.Size(), savedAt: at})
	}
	if len(images) == 0 {
		return nil
	}

	// The root and folder the image is shown in
	label, shownFolder := root.Label, relative
	if root.Mirror {
		label, shownFolder, _ = strings.Cut(relative, "/")
	}
	duplicate := func(image taggedImage, reason, replacedBy string) DuplicateImage {
		return DuplicateImage{Path: path.Join(folder, image.name), Root: label, Folder: shownFolder, Name: image.name, Size: image.size,
			SavedAt: image.savedAt.Unix(), Reason: reason, ReplacedBy: replacedBy}
	}

	// Copies with the same name and another file type, all but the newest
	found := []DuplicateImage{}
	listed := map[string]bool{}
	byStem := map[string][]taggedImage{}
	for _, image := range images {
		stem := strings.TrimSuffix(image.name, path.Ext(image.name))
		byStem[stem] = append(byStem[stem], image)
	}
	for _, copies := range byStem {
		newest := slices.MaxFunc(copies, func(a, b taggedImage) int { return a.savedAt.Compare(b.savedAt) })
		for _, image := range copies {
			if image.savedAt.Before(newest.savedAt) {
				found = append(found, duplicate(image, ReasonOlderCopy, newest.name))
				listed[image.name] = true
			}
		}
	}

	// Titlecards whose episode file was replaced
	if titlecard == nil {
		return found
	}
	episodeFolder := folder
	if root.Mirror {
		episodeFolder = libraryFolderFor(relative, root.LibraryPaths)
	}
	stems, readable := episodeFiles(episodeFolder)
	if episodeFolder == "" || !readable {
		return found
	}
	name := *titlecard
	name.EpisodeFolder = episodeFolder
	for _, image := range images {
		if listed[image.name] {
			continue
		}
		if replacement := name.replacedBy(image.name, stems); replacement != "" {
			old := duplicate(image, ReasonOldTitlecard, replacement)
			old.titlecard = name
			found = append(found, old)
		}
	}
	return found
}

// libraryFolderFor is the library folder a folder under the Path mirrors, like /data/tv/Show/Season 01 for tv/Show/Season 01.
// It's empty when no library folder ends with its first folder.
func libraryFolderFor(relative string, libraryPaths []string) string {
	first, _, _ := strings.Cut(relative, "/")
	for _, libraryPath := range libraryPaths {
		if lastPathPart(libraryPath) == first && first != "" {
			return path.Join(path.Dir(strings.TrimRight(libraryPath, "/")), relative)
		}
	}
	return ""
}

// RemoveDuplicates removes duplicates the last scan found. Each is checked again first: it must still have aura's tag,
// and the newer image or the episode file that replaced its titlecard's must still be there.
func RemoveDuplicates(ctx context.Context, paths []string) (result RemoveDuplicatesResult, Err logging.LogErrorInfo) {
	result = RemoveDuplicatesResult{Removed: []string{}, Skipped: map[string]string{}, Failed: map[string]string{}}
	if _, running := tasks.Running(tasks.KindDuplicateImages); running {
		return result, logging.LogErrorInfo{Message: "A scan for duplicate images is running", Help: "Remove them once the scan has finished"}
	}

	duplicates.Lock()
	defer duplicates.Unlock()
	byPath := map[string]DuplicateImage{}
	for _, image := range duplicates.images {
		byPath[image.Path] = image
	}
	removed := map[string]bool{}
	lines := []string{}
	defer func() {
		if len(paths) > 0 {
			logRemovedImages("Remove Duplicate Images", countImages(len(result.Removed), "removed")+", "+logging.FormatBytes(result.Freed)+" freed",
				lines, result.Skipped, result.Failed)
		}
	}()
	for _, imagePath := range paths {
		if ctx.Err() != nil {
			break
		}
		image, listed := byPath[imagePath]
		if !listed {
			result.Skipped[imagePath] = "it isn't in the last scan"
			continue
		}
		if reason := stillDuplicate(image); reason != "" {
			result.Skipped[imagePath] = reason
			continue
		}
		if err := os.Remove(imagePath); err != nil {
			result.Failed[imagePath] = err.Error()
			continue
		}
		removed[imagePath] = true
		result.Removed = append(result.Removed, imagePath)
		if image.Reason == ReasonOldTitlecard {
			lines = append(lines, imagePath+", its episode file was replaced by "+image.ReplacedBy)
		} else {
			lines = append(lines, imagePath+", replaced by "+image.ReplacedBy)
		}
		result.Freed += image.Size
	}
	duplicates.images = slices.DeleteFunc(duplicates.images, func(image DuplicateImage) bool { return removed[image.Path] })
	return result, logging.LogErrorInfo{}
}

// stillDuplicate is why an image isn't a duplicate any more, empty when it still is
func stillDuplicate(image DuplicateImage) string {
	at, found := savedAt(image.Path)
	if !found {
		return "it's gone or no longer an image aura saved"
	}
	switch image.Reason {
	case ReasonOlderCopy:
		newerAt, found := savedAt(path.Join(path.Dir(image.Path), image.ReplacedBy))
		if !found || !at.Before(newerAt) {
			return "the newer image is gone"
		}
	case ReasonOldTitlecard:
		stems, readable := episodeFiles(image.titlecard.EpisodeFolder)
		if !readable || image.titlecard.replacedBy(image.Name, stems) == "" {
			return "its episode file is back, or the new one is gone"
		}
	default:
		return "it isn't a duplicate"
	}
	return ""
}
