package middleware

import (
	"aura/utils/httpx"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompressJSON(t *testing.T) {
	body := `{"data":"` + strings.Repeat("aura ", 500) + `"}`
	tests := []struct {
		name, contentType, accept string
		wantGzip                  bool
	}{
		{name: "JSON", contentType: "application/json", accept: "gzip, deflate, br", wantGzip: true},
		{name: "JSON for a client without gzip", contentType: "application/json"},
		{name: "image", contentType: "image/jpeg", accept: "gzip"},
		{name: "zip", contentType: "application/zip", accept: "gzip"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := CompressJSON(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", test.contentType)
				w.WriteHeader(http.StatusInternalServerError)
				io.WriteString(w, body)
			}))
			req := httptest.NewRequest(http.MethodGet, "/api/home", nil)
			if test.accept != "" {
				req.Header.Set("Accept-Encoding", test.accept)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want 500", rec.Code)
			}
			if got := rec.Header().Get("Content-Encoding") == "gzip"; got != test.wantGzip {
				t.Fatalf("gzip = %v, want %v", got, test.wantGzip)
			}
			var reader io.Reader = rec.Body
			if test.wantGzip {
				if rec.Body.Len() >= len(body) {
					t.Fatalf("compressed size = %d, was %d", rec.Body.Len(), len(body))
				}
				unzipped, err := gzip.NewReader(rec.Body)
				if err != nil {
					t.Fatal(err)
				}
				reader = unzipped
			}
			if got, err := io.ReadAll(reader); err != nil || string(got) != body {
				t.Fatalf("body = %q, %v", got, err)
			}
		})
	}
}

// Live updates have to arrive straight away
func TestCompressJSONLeavesStreams(t *testing.T) {
	rec := httptest.NewRecorder()
	handler := CompressJSON(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stream, ok := httpx.StartSSE(w)
		if !ok {
			t.Fatal("streaming isn't supported")
		}
		stream.Send("hello")
		if !rec.Flushed || rec.Body.String() != "data: \"hello\"\n\n" {
			t.Errorf("the event wasn't sent straight away: %q", rec.Body.String())
		}
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/events", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	handler.ServeHTTP(rec, req)
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want none", got)
	}
}
