package installer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseSHA256Sums(t *testing.T) {
	sample := []byte("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  easytier-linux-x86_64-v2.7.2.zip\n" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb  *easytier-linux-aarch64-v2.7.2.zip\n")

	if got := ParseSHA256Sums(sample, "easytier-linux-x86_64-v2.7.2.zip"); got != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("unexpected amd64 sum: %q", got)
	}
	if got := ParseSHA256Sums(sample, "easytier-linux-aarch64-v2.7.2.zip"); got != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("unexpected arm64 sum: %q", got)
	}
	if got := ParseSHA256Sums(sample, "missing.zip"); got != "" {
		t.Fatalf("expected empty for missing asset, got %q", got)
	}
}

func TestFetchReleaseUsesMirrorFirst(t *testing.T) {
	directHits := 0
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		directHits++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer direct.Close()

	mirrorHits := 0
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mirrorHits++
		if !strings.HasPrefix(r.URL.Path, "/"+direct.URL+"/repos/") {
			t.Errorf("unexpected mirrored path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v2.7.2","assets":[]}`))
	}))
	defer mirror.Close()

	prev := apiBase
	apiBase = direct.URL
	defer func() { apiBase = prev }()

	rel, err := fetchRelease(context.Background(), "latest", mirror.URL)
	if err != nil {
		t.Fatalf("fetchRelease via mirror failed: %v", err)
	}
	if rel.TagName != "v2.7.2" {
		t.Fatalf("expected v2.7.2, got %s", rel.TagName)
	}
	if mirrorHits != 1 || directHits != 0 {
		t.Fatalf("expected mirrorHits=1 directHits=0, got %d/%d", mirrorHits, directHits)
	}
}

func TestFetchReleaseFallsBackToDirectWhenMirrorRejectsAPI(t *testing.T) {
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v2.7.2","assets":[]}`))
	}))
	defer direct.Close()

	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer mirror.Close()

	prev := apiBase
	apiBase = direct.URL
	defer func() { apiBase = prev }()

	rel, err := fetchRelease(context.Background(), "latest", mirror.URL+"/")
	if err != nil {
		t.Fatalf("fetchRelease fallback failed: %v", err)
	}
	if rel.TagName != "v2.7.2" {
		t.Fatalf("expected v2.7.2, got %s", rel.TagName)
	}
}
