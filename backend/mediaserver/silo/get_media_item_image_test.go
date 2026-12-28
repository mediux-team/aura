package silo

import (
	"aura/config"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetArtwork(t *testing.T) {
	const signedPath = "/bucket/a%2Fb/w500.webp?X-Amz-Credential=key%2Fus&X-Amz-Signature=abc"
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("X-Profile-Id") != "" {
			t.Errorf("the other host got Silo's headers for %s", r.URL.Path)
		}
		switch r.RequestURI {
		case "/poster/w500.webp", signedPath:
			w.Header().Set("Content-Type", "image/webp")
			_, _ = w.Write([]byte("cdn image"))
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!doctype html>"))
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer cdn.Close()

	silo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" || r.Header.Get("X-Profile-Id") != "profile" {
			t.Errorf("Silo didn't get its headers for %s", r.URL.Path)
		}
		if r.URL.Path == "/silo/api/v2/artwork/w500.webp" && r.URL.Query().Get("sig") == "a" {
			w.Header().Set("Content-Type", "image/webp")
			_, _ = w.Write([]byte("silo image"))
			return
		}
		// Silo's web page
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html>"))
	}))
	defer silo.Close()
	msConfig := config.Config_MediaServer{Type: "Silo", URL: silo.URL + "/silo", ApiToken: "token", UserID: "profile"}

	for _, tt := range []struct {
		name, artwork, want, wantErr string
	}{
		{name: "path on Silo", artwork: "/api/v2/artwork/w500.webp?sig=a", want: "silo image"},
		{name: "full URL on Silo", artwork: silo.URL + "/api/v2/artwork/w500.webp?sig=a", want: "silo image"},
		{name: "CDN", artwork: cdn.URL + "/poster/w500.webp", want: "cdn image"},
		{name: "signed S3 link", artwork: cdn.URL + signedPath, want: "cdn image"},
		{name: "expired link", artwork: cdn.URL + "/expired?X-Amz-Signature=abc", wantErr: "403"},
		{name: "web page from Silo", artwork: "/missing.webp", wantErr: "web page"},
		{name: "web page from the CDN", artwork: cdn.URL + "/page", wantErr: "web page"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data, Err := getArtwork(testContext(), msConfig, tt.artwork)
			if string(data) != tt.want {
				t.Errorf("image = %q, want %q", data, tt.want)
			}
			if (Err.Message != "") != (tt.wantErr != "") || !strings.Contains(Err.Message, tt.wantErr) {
				t.Errorf("error = %q, want %q", Err.Message, tt.wantErr)
			}
			if detail, _ := Err.Detail["artwork_url"].(string); strings.Contains(detail, "abc") {
				t.Errorf("the signature is in the error: %s", detail)
			}
		})
	}
}
