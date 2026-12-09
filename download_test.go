package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func serve(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body)) //nolint:errcheck
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDownloadAssetWritesFileAndMarker(t *testing.T) {
	dir := t.TempDir()
	srv := serve(t, 200, "hello")
	asset := AssetInfo{Name: "a.bin", URL: srv.URL, ReleaseTag: "v2", Size: 5}

	msg := downloadAsset(context.Background(), asset, "", dir, &ProgressState{})()
	if _, ok := msg.(downloadCompleteMsg); !ok {
		t.Fatalf("unexpected msg: %#v", msg)
	}
	p := filepath.Join(dir, "a.bin")
	if b, _ := os.ReadFile(p); string(b) != "hello" {
		t.Fatalf("content = %q", b)
	}
	if got := readMarker(p); got != "v2" {
		t.Fatalf("marker = %q", got)
	}
	if _, err := os.Stat(p + ".part"); !os.IsNotExist(err) {
		t.Fatalf(".part left behind: %v", err)
	}
}

func TestDownloadAssetFailureKeepsExistingFile(t *testing.T) {
	cases := map[string]struct {
		status int
		digest string
	}{
		"http error":        {500, ""},
		"checksum mismatch": {200, "sha256:deadbeef"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, "a.bin")
			if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := writeMarker(p, "v1"); err != nil {
				t.Fatal(err)
			}
			srv := serve(t, c.status, "new")
			asset := AssetInfo{Name: "a.bin", URL: srv.URL, ReleaseTag: "v2", Size: 3, Digest: c.digest}

			msg := downloadAsset(context.Background(), asset, "", dir, &ProgressState{})()
			if _, ok := msg.(downloadErrorMsg); !ok {
				t.Fatalf("unexpected msg: %#v", msg)
			}
			if b, _ := os.ReadFile(p); string(b) != "old" {
				t.Fatalf("content = %q", b)
			}
			if got := readMarker(p); got != "v1" {
				t.Fatalf("marker = %q", got)
			}
			if _, err := os.Stat(p + ".part"); !os.IsNotExist(err) {
				t.Fatalf(".part left behind: %v", err)
			}
		})
	}
}

func TestMarkerPath(t *testing.T) {
	if got := markerPath("/x/y/a.iso"); got != "/x/y/.a.iso.afetch" {
		t.Fatalf("got %q", got)
	}
}
