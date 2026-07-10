package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunDownloadsLatestReleaseAssetAndInstallsIt(t *testing.T) {
	archive := releaseArchive(t, map[string]string{
		"codex-switch": "new-binary",
		"cs":           "new-binary",
	})
	sum := sha256.Sum256(archive)
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/life-better/codex-switch/releases/latest":
			fmt.Fprintf(w, `{
				"tag_name": "v1.2.3",
				"assets": [
					{"name":"codex-switch_Darwin_arm64.tar.gz","browser_download_url":"%s/asset"},
					{"name":"checksums.txt","browser_download_url":"%s/checksums.txt"}
				]
			}`, serverURL, serverURL)
		case "/asset":
			_, _ = w.Write(archive)
		case "/checksums.txt":
			fmt.Fprintf(w, "%x  codex-switch_Darwin_arm64.tar.gz\n", sum)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	serverURL = server.URL

	targetDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(targetDir, "codex-switch"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "cs"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	result, err := Run(Options{
		APIURL:    server.URL + "/repos/life-better/codex-switch/releases/latest",
		OS:        "darwin",
		Arch:      "arm64",
		TargetDir: targetDir,
		PathEnv:   targetDir,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Version != "v1.2.3" {
		t.Fatalf("Version = %q, want v1.2.3", result.Version)
	}
	for _, name := range []string{"codex-switch", "cs"} {
		data, err := os.ReadFile(filepath.Join(targetDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "new-binary" {
			t.Fatalf("%s = %q, want new-binary", name, data)
		}
	}
}

func TestRunRejectsChecksumMismatchWithoutOverwritingInstall(t *testing.T) {
	archive := releaseArchive(t, map[string]string{"codex-switch": "new-binary"})
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/life-better/codex-switch/releases/latest":
			fmt.Fprintf(w, `{
				"tag_name": "v1.2.3",
				"assets": [
					{"name":"codex-switch_Linux_amd64.tar.gz","browser_download_url":"%s/asset"},
					{"name":"checksums.txt","browser_download_url":"%s/checksums.txt"}
				]
			}`, serverURL, serverURL)
		case "/asset":
			_, _ = w.Write(archive)
		case "/checksums.txt":
			fmt.Fprintln(w, "000000  codex-switch_Linux_amd64.tar.gz")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	serverURL = server.URL

	targetDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(targetDir, "codex-switch"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "cs"), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := Run(Options{
		APIURL:    server.URL + "/repos/life-better/codex-switch/releases/latest",
		OS:        "linux",
		Arch:      "amd64",
		TargetDir: targetDir,
	})
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("Run() error = %v, want checksum error", err)
	}
	data, err := os.ReadFile(filepath.Join(targetDir, "codex-switch"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old" {
		t.Fatalf("installed binary was overwritten on checksum failure: %q", data)
	}
}

func TestDefaultAPIURLTargetsPublicRepository(t *testing.T) {
	if !strings.Contains(defaultAPIURL, "api.github.com/repos/life-better/codex-switch/releases/latest") {
		t.Fatalf("defaultAPIURL = %q, want life-better/codex-switch latest release", defaultAPIURL)
	}
}

func releaseArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	for name, content := range files {
		data := []byte(content)
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
