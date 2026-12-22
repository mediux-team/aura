package utils

import (
	"aura/config"
	"aura/models"
	"fmt"
	maps0 "maps"
	"regexp"
	"strings"
	"time"
)

var templateVarRegex = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.-]+)\s*\}\}`)

// RenderTemplate replaces {{Variable}} tokens with values from vars.
// Unknown variables are left unchanged.
func RenderTemplate(input string, vars map[string]string) string {
	if input == "" {
		return input
	}

	return templateVarRegex.ReplaceAllStringFunc(input, func(token string) string {
		m := templateVarRegex.FindStringSubmatch(token)
		if len(m) < 2 {
			return token
		}
		key := strings.TrimSpace(m[1])
		if val, ok := vars[key]; ok {
			return val
		}
		return token
	})
}

func MergeTemplateVars(maps ...map[string]string) map[string]string {
	out := make(map[string]string)
	for _, m := range maps {
		maps0.Copy(out, m)
	}
	return out
}

func BaseTemplateVars() map[string]string {
	return map[string]string{
		"AppName":         config.AppName,
		"AppVersion":      config.AppVersion,
		"AppPort":         fmt.Sprintf("%d", config.AppPort),
		"AppAuthor":       config.AppAuthor,
		"AppLicense":      config.AppLicense,
		"MediaServerName": config.MediaServerName,
		"MediaServerType": config.Current.MediaServer.Type,
		"Timestamp":       time.Now().Format("2006-01-02 15:04:05"),
		"NewLine":         "\n",
		"Tab":             "\t",
	}
}

func TemplateVars_AppStartup(appName, appVersion string, appPort int) map[string]string {
	servers := MediaServerNames()
	label := "Media Server"
	if len(servers) > 1 {
		label = "Media Servers"
	}
	return MergeTemplateVars(
		BaseTemplateVars(),
		map[string]string{
			"MediaServers":     strings.Join(servers, ", "),
			"MediaServerLabel": label,
		},
	)
}

// MediaServerNames is each media server aura uses with its type, like "MooseBoxx (Plex)", the main one first
func MediaServerNames() []string {
	named := func(name, serverType string) string {
		if name == "" {
			return serverType
		}
		return name + " (" + serverType + ")"
	}
	// The main server's name is the one it reports
	mainName := config.MediaServerName
	if mainName == "" {
		mainName = config.Current.MediaServer.Name
	}
	names := []string{named(mainName, config.Current.MediaServer.Type)}
	for _, server := range config.Current.MediaServers {
		if server.Enabled && !server.IsMain() {
			names = append(names, named(server.Name, server.Type))
		}
	}
	return names
}

func TemplateVars_TestNotification() map[string]string {
	return MergeTemplateVars(
		BaseTemplateVars(),
	)
}

func TemplateVars_Autodownload(mediaItem models.MediaItem, setItem models.DBPosterSetDetail, image models.ImageFile, reasonTitle string, reason string) map[string]string {
	return MergeTemplateVars(
		BaseTemplateVars(),
		map[string]string{
			"MediaItemTitle":        mediaItem.Title,
			"MediaItemYear":         fmt.Sprintf("%d", mediaItem.Year),
			"MediaItemTMDBID":       mediaItem.TMDB_ID,
			"MediaItemLibraryTitle": mediaItem.LibraryTitle,
			"MediaItemRatingKey":    mediaItem.RatingKey,
			"MediaItemType":         mediaItem.Type,
			"SetID":                 setItem.ID,
			"SetTitle":              setItem.Title,
			"SetType":               setItem.Type,
			"SetCreator":            setItem.Creator,
			"ImageName":             GetFileDownloadName(mediaItem.Title, image),
			"ImageType":             image.Type,
			"ReasonTitle":           reasonTitle,
			"Reason":                reason,
		},
	)
}

// TemplateVars_NewSetsAvailableForIgnoredItems is the variables of an ignored item that has sets now.
// sets is every set, or only the new ones when newSets is true.
func TemplateVars_NewSetsAvailableForIgnoredItems(mediaItem models.MediaItem, sets []models.SetRef, standalone []models.StandaloneAsset, newSets bool) map[string]string {
	newWord := ""
	if newSets {
		newWord = "new "
	}
	// Sets, standalone images, or both
	counts := []string{}
	if len(sets) > 0 || len(standalone) == 0 {
		counts = append(counts, countText(len(sets), newWord+"set", newWord+"sets"))
	}
	if len(standalone) > 0 {
		counts = append(counts, countText(len(standalone), newWord+"standalone image", newWord+"standalone images"))
	}
	count := strings.Join(counts, " and ")
	what := "Sets"
	switch {
	case len(sets) == 0 && len(standalone) > 0:
		what = "Standalone Images"
	case len(standalone) > 0:
		what = "Sets and Standalone Images"
	}

	title := what + " Now Available"
	reason := fmt.Sprintf("'%s' now has %s on MediUX. You ignored it until a set was available, so %s is no longer ignoring it.", mediaItem.Title, count, config.AppName)
	if newSets {
		title = "New " + what + " Available"
		reason = fmt.Sprintf("'%s' has %s on MediUX since you ignored it, so %s is no longer ignoring it.", mediaItem.Title, count, config.AppName)
	}
	if len(sets) > 0 {
		listTitle := "Sets"
		if newSets {
			listTitle = "New Sets"
		}
		if len(sets) == 1 {
			listTitle = strings.TrimSuffix(listTitle, "s")
		}
		reason += "\n\n" + listTitle + ":\n" + bulletList(setList(sets, ignoredItemSetsListed))
	}
	if len(standalone) > 0 {
		listTitle := "Standalone Images"
		if newSets {
			listTitle = "New Standalone Images"
		}
		if len(standalone) == 1 {
			listTitle = strings.TrimSuffix(listTitle, "s")
		}
		reason += "\n\n" + listTitle + ":\n" + bulletList(standaloneList(standalone, ignoredItemSetsListed))
	}
	return MergeTemplateVars(
		BaseTemplateVars(),
		map[string]string{
			"MediaItemTitle":        mediaItem.Title,
			"MediaItemYear":         fmt.Sprintf("%d", mediaItem.Year),
			"MediaItemTMDBID":       mediaItem.TMDB_ID,
			"MediaItemLibraryTitle": mediaItem.LibraryTitle,
			"MediaItemRatingKey":    mediaItem.RatingKey,
			"MediaItemType":         mediaItem.Type,
			"SetCount":              fmt.Sprintf("%d", len(sets)),
			"StandaloneCount":       fmt.Sprintf("%d", len(standalone)),
			"SetCountText":          count,
			"ReasonTitle":           title,
			"Reason":                reason,
		},
	)
}

// ignoredItemSetsListed is how many sets an ignored item's notification lists
const ignoredItemSetsListed = 5

// standaloneList is "Poster and Backdrop by creator" for each creator's standalone images, up to limit creators, then "and 3 more"
func standaloneList(standalone []models.StandaloneAsset, limit int) []string {
	creators := []string{}
	names := map[string][]string{}
	for _, asset := range standalone {
		if _, found := names[asset.Creator]; !found {
			creators = append(creators, asset.Creator)
		}
		names[asset.Creator] = append(names[asset.Creator], GetFileDownloadName("", asset.ImageFile))
	}
	lines := []string{}
	for _, creator := range creators[:min(len(creators), limit)] {
		lines = append(lines, fmt.Sprintf("%s by %s", joinNames(names[creator]), creator))
	}
	if len(creators) > limit {
		lines = append(lines, fmt.Sprintf("and %d more", len(creators)-limit))
	}
	return lines
}

// setList is "Title by creator" for each set, up to limit, then "and 3 more"
func setList(sets []models.SetRef, limit int) []string {
	lines := []string{}
	for _, set := range sets[:min(len(sets), limit)] {
		lines = append(lines, fmt.Sprintf("%s by %s", set.Title, set.Creator))
	}
	if len(sets) > limit {
		lines = append(lines, fmt.Sprintf("and %d more", len(sets)-limit))
	}
	return lines
}

// TemplateVars_NewSetsAvailableForSavedItems is the variables of a watched saved item's new sets, and the sets you have saved
func TemplateVars_NewSetsAvailableForSavedItems(mediaItem models.MediaItem, newSets, saved []models.SetRef) map[string]string {
	count := countText(len(newSets), "new set", "new sets")
	listTitle := "New Sets"
	if len(newSets) == 1 {
		listTitle = "New Set"
	}
	reason := fmt.Sprintf("'%s' has %s on MediUX since %s last checked.\n\n%s:\n%s", mediaItem.Title, count, config.AppName, listTitle, bulletList(setList(newSets, ignoredItemSetsListed)))
	switch savedLines := setList(saved, len(saved)); len(savedLines) {
	case 0:
	case 1:
		reason += "\n\nSaved: " + savedLines[0]
	default:
		reason += "\n\nSaved:\n" + bulletList(savedLines)
	}
	return MergeTemplateVars(
		BaseTemplateVars(),
		map[string]string{
			"MediaItemTitle":        mediaItem.Title,
			"MediaItemYear":         fmt.Sprintf("%d", mediaItem.Year),
			"MediaItemTMDBID":       mediaItem.TMDB_ID,
			"MediaItemLibraryTitle": mediaItem.LibraryTitle,
			"MediaItemRatingKey":    mediaItem.RatingKey,
			"MediaItemType":         mediaItem.Type,
			"SetCount":              fmt.Sprintf("%d", len(newSets)),
			"SetCountText":          count,
			"ReasonTitle":           "New Sets Available",
			"Reason":                reason,
		},
	)
}

// ItemMissing is what aura did about an item that isn't on the main media server
type ItemMissing struct {
	Ignored         bool // aura stopped ignoring it
	RemoveAfterDays int  // Its saved sets are removed after this many days missing, 0 when they're kept
	Removed         bool // Its saved sets were removed
}

// days is a number of days, like 1 day or 30 days
func days(n int) string {
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}

// TemplateVars_CheckForMediaItemChangesJob is the variables of an item that isn't on the main media server anymore.
// saved is its saved sets.
func TemplateVars_CheckForMediaItemChangesJob(mediaItem models.MediaItem, saved []models.SetRef, missing ItemMissing) map[string]string {
	server := config.MediaServerName
	if server == "" {
		server = config.Current.MediaServer.Name
	}
	where := fmt.Sprintf("in %s on %s", mediaItem.LibraryTitle, server)
	if server == "" {
		where = fmt.Sprintf("in %s on your media server", mediaItem.LibraryTitle)
	}
	reasonTitle := "Item Missing from Media Server"
	reason := fmt.Sprintf("'%s' wasn't found %s.", mediaItem.Title, where)
	action := fmt.Sprintf("It has saved sets, so %s is keeping them.", config.AppName)
	moreInfo := "Check that it still exists. If it was removed, delete its saved sets on the Saved Items page."
	switch {
	case missing.Removed:
		reasonTitle = "Saved Sets Removed"
		reason = fmt.Sprintf("'%s' wasn't found %s for %s, so %s removed its saved sets.", mediaItem.Title, where, days(missing.RemoveAfterDays), config.AppName)
		action = ""
		moreInfo = "If it comes back, download its sets again."
	case missing.Ignored:
		reason = fmt.Sprintf("'%s' wasn't found %s, so %s stopped ignoring it.", mediaItem.Title, where, config.AppName)
		action = ""
		moreInfo = "If it comes back and you still want it ignored, ignore it again."
	case missing.RemoveAfterDays > 0:
		action = fmt.Sprintf("It has saved sets, so %s is keeping them for %s.", config.AppName, days(missing.RemoveAfterDays))
		moreInfo = "If it comes back by then, nothing changes. If it doesn't, its saved sets are removed."
	}
	text := strings.TrimSpace(strings.Join([]string{reason, action, moreInfo}, " "))
	text = strings.ReplaceAll(text, "  ", " ")
	switch lines := setList(saved, len(saved)); len(lines) {
	case 0:
	case 1:
		text += "\n\nSaved: " + lines[0]
	default:
		text += "\n\nSaved:\n" + bulletList(lines)
	}
	return MergeTemplateVars(
		BaseTemplateVars(),
		map[string]string{
			"MediaItemTitle":        mediaItem.Title,
			"MediaItemYear":         fmt.Sprintf("%d", mediaItem.Year),
			"MediaItemTMDBID":       mediaItem.TMDB_ID,
			"MediaItemLibraryTitle": mediaItem.LibraryTitle,
			"MediaItemRatingKey":    mediaItem.RatingKey,
			"MediaItemType":         mediaItem.Type,
			"ReasonTitle":           reasonTitle,
			"Reason":                text,
			"Action":                action,
			"MoreInfo":              moreInfo,
		},
	)
}

// TemplateVars_JobFailed is the variables of a job that failed. next is when it runs next, zero when it isn't scheduled.
func TemplateVars_JobFailed(jobName, message string, next time.Time) map[string]string {
	reason := fmt.Sprintf("The %s job failed.\n\nError: %s", jobName, message)
	nextRun := ""
	if !next.IsZero() {
		nextRun = next.Format(DisplayDateFormat)
		reason += "\nNext Run: " + nextRun
	}
	return MergeTemplateVars(
		BaseTemplateVars(),
		map[string]string{
			"JobName":     jobName,
			"Error":       message,
			"NextRun":     nextRun,
			"ReasonTitle": "Job Failed",
			"Reason":      reason,
		},
	)
}

func TemplateVars_SonarrNotification(mediaItem models.MediaItem, setItem models.DBPosterSetDetail, image models.ImageFile, reasonTitle string, reason string, result string) map[string]string {
	return MergeTemplateVars(
		BaseTemplateVars(),
		map[string]string{
			"MediaItemTitle":        mediaItem.Title,
			"MediaItemYear":         fmt.Sprintf("%d", mediaItem.Year),
			"MediaItemTMDBID":       mediaItem.TMDB_ID,
			"MediaItemLibraryTitle": mediaItem.LibraryTitle,
			"MediaItemRatingKey":    mediaItem.RatingKey,
			"MediaItemType":         mediaItem.Type,
			"SetID":                 setItem.ID,
			"SetTitle":              setItem.Title,
			"SetType":               setItem.Type,
			"SetCreator":            setItem.Creator,
			"ImageName":             GetFileDownloadName(mediaItem.Title, image),
			"ImageType":             image.Type,
			"ReasonTitle":           reasonTitle,
			"Reason":                reason,
			"Result":                result,
		},
	)
}
