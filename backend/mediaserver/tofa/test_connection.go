package tofa

import (
	"aura/config"
	"aura/logging"
	"aura/utils/httpx"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// The capabilities aura needs from Tofa
var requiredCapabilities = []string{"artwork.season_posters", "artwork.episode_stills"}

func (t *Tofa) TestConnection(ctx context.Context, msConfig config.Config_MediaServer) (connectionOK bool, serverName string, serverVersion string, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Tofa: Checking Media Server Connection", logging.LevelDebug)
	// An attempt is shown when it failed
	logAction.HideEmptySteps()
	defer logAction.Complete()

	var lastErr logging.LogErrorInfo

	// Try up to 3 times with a 5 second delay between attempts, once when someone is waiting
	attempts := httpx.ConnectionAttempts(ctx)
	for attempt := 1; attempt <= attempts; attempt++ {
		attemptAction := logAction.AddSubAction(fmt.Sprintf("Attempt %d to connect to Tofa", attempt), logging.LevelTrace)
		serverVersion, lastErr = getServerInfo(ctx, msConfig)
		if lastErr.Message == "" {
			logAction.SetOutcomef("connected to Tofa %s", serverVersion)
			return true, "Tofa", serverVersion, logging.LogErrorInfo{}
		}
		attemptAction.AppendWarning(fmt.Sprintf("attempt_%d", attempt), map[string]any{"error": lastErr.Message})

		// If the API Key was rejected, or Tofa is missing something aura needs, there is no need to retry
		if isAuthError(lastErr) {
			lastErr.Help = "Ensure the API Key is valid, has not been revoked, and can edit metadata"
			break
		}
		if lastErr.Detail["missing_capabilities"] != nil {
			break
		}
		if attempt < attempts {
			time.Sleep(5 * time.Second)
		}
	}

	// All attempts failed
	return false, "", "", lastErr
}

func getServerInfo(ctx context.Context, msConfig config.Config_MediaServer) (serverVersion string, Err logging.LogErrorInfo) {
	u, err := apiURL(msConfig.URL, "system", "info")
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return "", logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}
	_, respBody, Err := makeRequest(ctx, msConfig, u.String(), "GET", nil)
	if Err.Message != "" {
		return "", Err
	}
	var info TofaSystemInfo
	Err = httpx.DecodeResponseToJSON(ctx, respBody, &info, "Tofa System Info Response")
	if Err.Message != "" {
		return "", Err
	}
	if info.Version == "" {
		return "", logging.LogErrorInfo{
			Message: "Failed to retrieve Tofa server version",
			Help:    "Ensure the URL points to a Tofa server",
			Detail:  map[string]any{"URL": u.String()},
		}
	}

	// Older Tofa servers can't set season posters or episode stills
	missing := []string{}
	for _, capability := range requiredCapabilities {
		if !slices.Contains(info.Capabilities, capability) {
			missing = append(missing, capability)
		}
	}
	if len(missing) > 0 {
		return "", logging.LogErrorInfo{
			Message: fmt.Sprintf("Tofa %s is missing features aura needs", info.Version),
			Help:    "Update your Tofa server",
			Detail:  map[string]any{"missing_capabilities": strings.Join(missing, ", "), "server_version": info.Version},
		}
	}

	// System Info works without a key, so check the API Key with the current user
	u, _ = apiURL(msConfig.URL, "users", "me")
	_, _, Err = makeRequest(ctx, msConfig, u.String(), "GET", nil)
	if Err.Message != "" {
		return "", Err
	}

	return info.Version, logging.LogErrorInfo{}
}
