package config

const (
	TemplateTypeAppStartup                      = "app_startup"
	TemplateTypeTestNotification                = "test_notification"
	TemplateTypeAutodownload                    = "autodownload"
	TemplateTypeAutodownloadSummary             = "autodownload_summary"
	TemplateTypeDownloadQueue                   = "download_queue"
	TemplateTypeNewItemAutoDownload             = "new_item_auto_download"
	TemplateTypeNewSetsAvailableForIgnoredItems = "new_sets_available_for_ignored_items"
	TemplateTypeNewSetsAvailableForSavedItems   = "new_sets_available_for_saved_items"
	TemplateTypeCheckForMediaItemChangesJob     = "check_for_media_item_changes_job"
	TemplateTypeJobFailed                       = "job_failed"
	TemplateTypeSonarrNotification              = "sonarr_notification"
	TemplateTypeSiloPlugin                      = "silo_plugin"
	TemplateTypeFooter                          = "footer"
)

var BaseTemplateVariables = []string{
	"{{AppName}}",
	"{{AppVersion}}",
	"{{AppPort}}",
	"{{AppAuthor}}",
	"{{AppLicense}}",
	"{{MediaServerName}}",
	"{{MediaServerType}}",
	"{{Timestamp}}",
	"{{NewLine}}",
	"{{Tab}}",
}

var MediaItemVariables = []string{
	"{{MediaItemTitle}}",
	"{{MediaItemYear}}",
	"{{MediaItemTMDBID}}",
	"{{MediaItemLibraryTitle}}",
	"{{MediaItemRatingKey}}",
	"{{MediaItemType}}",
}

var SetItemVariables = []string{
	"{{SetID}}",
	"{{SetTitle}}",
	"{{SetType}}",
	"{{SetCreator}}",
}

var ImageVariables = []string{
	"{{ImageName}}",
	"{{ImageType}}",
}

var DownloadReasonVariables = []string{
	"{{ReasonTitle}}",
	"{{Reason}}",
}

// FooterVariables are the footer's own variables
var FooterVariables = []string{
	"{{Library}}",
	"{{DateTime}}",
}

type NotificationTemplateVariableCatalog struct {
	TemplateVariables map[string][]string         `json:"template_variables"`
	DefaultTemplates  Config_NotificationTemplate `json:"default_templates"` // The built-in templates, for Restore Default
	DefaultFooter     string                      `json:"default_footer"`    // The built-in footer, for Restore Default
}

func AllowedTemplateVariables(templateType string) []string {
	switch templateType {
	case TemplateTypeAppStartup:
		return mergeTemplateVariableGroups(BaseTemplateVariables, []string{"{{MediaServers}}", "{{MediaServerLabel}}"})
	case TemplateTypeTestNotification:
		return mergeTemplateVariableGroups(BaseTemplateVariables)
	case TemplateTypeAutodownload:
		return mergeTemplateVariableGroups(
			BaseTemplateVariables,
			MediaItemVariables,
			SetItemVariables,
			ImageVariables,
			DownloadReasonVariables,
			[]string{"{{Source}}"},
		)
	case TemplateTypeAutodownloadSummary:
		return mergeTemplateVariableGroups(
			BaseTemplateVariables,
			DownloadReasonVariables,
			[]string{
				"{{ItemCount}}",
				"{{ImageCount}}",
				"{{FailedCount}}",
				"{{Source}}",
			},
		)
	case TemplateTypeDownloadQueue:
		return mergeTemplateVariableGroups(
			BaseTemplateVariables,
			MediaItemVariables,
			SetItemVariables,
			DownloadReasonVariables,
			[]string{
				"{{Source}}",
				"{{Note}}",
			},
		)
	case TemplateTypeNewItemAutoDownload:
		return mergeTemplateVariableGroups(
			BaseTemplateVariables,
			MediaItemVariables,
			SetItemVariables,
			DownloadReasonVariables,
			[]string{"{{Source}}"},
		)
	case TemplateTypeSiloPlugin:
		return mergeTemplateVariableGroups(
			BaseTemplateVariables,
			MediaItemVariables,
			SetItemVariables,
			DownloadReasonVariables,
			[]string{"{{Source}}"},
		)
	case TemplateTypeNewSetsAvailableForIgnoredItems:
		return mergeTemplateVariableGroups(
			BaseTemplateVariables,
			MediaItemVariables,
			[]string{
				"{{SetCount}}",
				"{{SetCountText}}",
				"{{StandaloneCount}}",
				"{{ReasonTitle}}",
				"{{Reason}}",
			},
		)
	case TemplateTypeNewSetsAvailableForSavedItems:
		return mergeTemplateVariableGroups(
			BaseTemplateVariables,
			MediaItemVariables,
			[]string{
				"{{SetCount}}",
				"{{SetCountText}}",
				"{{ReasonTitle}}",
				"{{Reason}}",
			},
		)
	case TemplateTypeCheckForMediaItemChangesJob:
		return mergeTemplateVariableGroups(
			BaseTemplateVariables,
			MediaItemVariables,
			[]string{
				"{{ReasonTitle}}",
				"{{Reason}}",
				"{{Action}}",
				"{{MoreInfo}}",
			},
		)
	case TemplateTypeJobFailed:
		return mergeTemplateVariableGroups(
			BaseTemplateVariables,
			[]string{
				"{{JobName}}",
				"{{Error}}",
				"{{NextRun}}",
				"{{ReasonTitle}}",
				"{{Reason}}",
			},
		)
	case TemplateTypeSonarrNotification:
		return mergeTemplateVariableGroups(
			BaseTemplateVariables,
			MediaItemVariables,
			SetItemVariables,
			ImageVariables,
			DownloadReasonVariables,
			[]string{
				"{{Result}}",
				"{{Source}}",
			},
		)
	case TemplateTypeFooter:
		return mergeTemplateVariableGroups(BaseTemplateVariables, FooterVariables)
	default:
		return []string{}
	}
}

func GetNotificationTemplateVariableCatalog() NotificationTemplateVariableCatalog {
	return NotificationTemplateVariableCatalog{
		TemplateVariables: map[string][]string{
			TemplateTypeAppStartup:                      AllowedTemplateVariables(TemplateTypeAppStartup),
			TemplateTypeTestNotification:                AllowedTemplateVariables(TemplateTypeTestNotification),
			TemplateTypeAutodownload:                    AllowedTemplateVariables(TemplateTypeAutodownload),
			TemplateTypeAutodownloadSummary:             AllowedTemplateVariables(TemplateTypeAutodownloadSummary),
			TemplateTypeDownloadQueue:                   AllowedTemplateVariables(TemplateTypeDownloadQueue),
			TemplateTypeNewItemAutoDownload:             AllowedTemplateVariables(TemplateTypeNewItemAutoDownload),
			TemplateTypeNewSetsAvailableForIgnoredItems: AllowedTemplateVariables(TemplateTypeNewSetsAvailableForIgnoredItems),
			TemplateTypeNewSetsAvailableForSavedItems:   AllowedTemplateVariables(TemplateTypeNewSetsAvailableForSavedItems),
			TemplateTypeCheckForMediaItemChangesJob:     AllowedTemplateVariables(TemplateTypeCheckForMediaItemChangesJob),
			TemplateTypeJobFailed:                       AllowedTemplateVariables(TemplateTypeJobFailed),
			TemplateTypeSonarrNotification:              AllowedTemplateVariables(TemplateTypeSonarrNotification),
			TemplateTypeSiloPlugin:                      AllowedTemplateVariables(TemplateTypeSiloPlugin),
			TemplateTypeFooter:                          AllowedTemplateVariables(TemplateTypeFooter),
		},
		DefaultTemplates: DefaultNotificationTemplates(),
		DefaultFooter:    DefaultNotificationFooter,
	}
}

func mergeTemplateVariableGroups(groups ...[]string) []string {
	seen := make(map[string]struct{})
	merged := make([]string, 0)

	for _, group := range groups {
		for _, variable := range group {
			if _, ok := seen[variable]; ok {
				continue
			}
			seen[variable] = struct{}{}
			merged = append(merged, variable)
		}
	}

	return merged
}
