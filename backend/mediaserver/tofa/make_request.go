package tofa

import (
	"aura/config"
	"aura/logging"
	"aura/utils/httpx"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path"
	"strings"
)

func makeRequest(ctx context.Context, msConfig config.Config_MediaServer, url string, method string, body []byte) (resp *http.Response, respBody []byte, Err logging.LogErrorInfo) {
	return makeRequestWithHeaders(ctx, msConfig, url, method, body, nil)
}

// makeRequestWithHeaders is makeRequest with more headers
func makeRequestWithHeaders(ctx context.Context, msConfig config.Config_MediaServer, url string, method string, body []byte, extraHeaders map[string]string) (resp *http.Response, respBody []byte, Err logging.LogErrorInfo) {
	headers := map[string]string{
		"Authorization": fmt.Sprintf("Bearer %s", msConfig.ApiToken),
		"Accept":        "application/json",
	}
	if body != nil {
		headers["Content-Type"] = "application/json"
	}
	maps.Copy(headers, extraHeaders)

	resp, respBody, Err = httpx.MakeHTTPRequest(ctx, url, method, headers, 60, body, "Tofa")
	if Err.Message != "" {
		return nil, nil, Err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Decode the Error Response from Tofa
		var tofaErr TofaErrorResponse
		_ = json.Unmarshal(respBody, &tofaErr)

		message := fmt.Sprintf("Tofa Server returned a %d status code", resp.StatusCode)
		if tofaErr.Error != "" {
			message = fmt.Sprintf("%s (%s)", message, tofaErr.Error)
		}
		help := "Check the response from the server for more details"
		if tofaErr.Message != "" {
			help = tofaErr.Message
		}
		return nil, nil, logging.LogErrorInfo{
			Message: message,
			Help:    help,
			Detail:  map[string]any{"status_code": resp.StatusCode, "code": tofaErr.Code, "error_body": string(respBody)},
		}
	}

	return resp, respBody, logging.LogErrorInfo{}
}

// apiURL is a Tofa API URL, like /api/v1/media/{id}
func apiURL(baseURL string, pathParts ...string) (*url.URL, error) {
	return serverURL(baseURL, append([]string{"api", "v1"}, pathParts...)...)
}

// serverURL is a URL on the Tofa server outside the API, like /cache/{path}
func serverURL(baseURL string, pathParts ...string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil {
		return nil, err
	}
	u.Path = path.Join(append([]string{"/", u.Path}, pathParts...)...)
	return u, nil
}

func isAuthError(Err logging.LogErrorInfo) bool {
	statusCode, _ := Err.Detail["status_code"].(int)
	return statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden
}

func isNotFoundError(Err logging.LogErrorInfo) bool {
	statusCode, _ := Err.Detail["status_code"].(int)
	return statusCode == http.StatusNotFound
}
