package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/sclihuiming/codex-switch/internal/install"
)

const defaultAPIURL = "https://api.github.com/repos/sclihuiming/codex-switch/releases/latest"

type Options struct {
	APIURL    string
	TargetDir string
	Home      string
	PathEnv   string
	OS        string
	Arch      string
	Client    *http.Client
}

type Result struct {
	Version    string
	AssetName  string
	TargetPath string
	AliasPath  string
	PathAdvice string
}

type release struct {
	TagName string  `json:"tag_name"`
	Assets  []asset `json:"assets"`
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

func Run(opts Options) (Result, error) {
	client := opts.Client
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	apiURL := opts.APIURL
	if apiURL == "" {
		apiURL = defaultAPIURL
	}
	osName := opts.OS
	if osName == "" {
		osName = runtime.GOOS
	}
	arch := opts.Arch
	if arch == "" {
		arch = runtime.GOARCH
	}
	assetName, err := assetName(osName, arch)
	if err != nil {
		return Result{}, err
	}

	ctx := context.Background()
	rel, err := fetchRelease(ctx, client, apiURL)
	if err != nil {
		return Result{}, err
	}
	binaryAsset, ok := findAsset(rel.Assets, assetName)
	if !ok {
		return Result{}, fmt.Errorf("release %s does not include asset %s", rel.TagName, assetName)
	}
	checksums, ok := findAsset(rel.Assets, "checksums.txt")
	if !ok {
		return Result{}, fmt.Errorf("release %s does not include checksums.txt", rel.TagName)
	}

	checksumData, err := download(ctx, client, checksums.URL)
	if err != nil {
		return Result{}, fmt.Errorf("download checksums.txt: %w", err)
	}
	expected, err := checksumFor(string(checksumData), assetName)
	if err != nil {
		return Result{}, err
	}
	archiveData, err := download(ctx, client, binaryAsset.URL)
	if err != nil {
		return Result{}, fmt.Errorf("download %s: %w", assetName, err)
	}
	if err := verifyChecksum(archiveData, expected); err != nil {
		return Result{}, fmt.Errorf("verify %s checksum: %w", assetName, err)
	}

	tempDir, err := os.MkdirTemp("", "codex-switch-upgrade-*")
	if err != nil {
		return Result{}, fmt.Errorf("create upgrade temp dir: %w", err)
	}
	defer os.RemoveAll(tempDir)
	source, err := extractCodexSwitch(archiveData, tempDir)
	if err != nil {
		return Result{}, err
	}
	installed, err := install.Run(install.Options{
		Source:    source,
		TargetDir: opts.TargetDir,
		Home:      opts.Home,
		PathEnv:   opts.PathEnv,
		Force:     true,
	})
	if err != nil {
		return Result{}, err
	}
	return Result{
		Version:    rel.TagName,
		AssetName:  assetName,
		TargetPath: installed.TargetPath,
		AliasPath:  installed.AliasPath,
		PathAdvice: installed.PathAdvice,
	}, nil
}

func assetName(osName, arch string) (string, error) {
	var goos string
	switch osName {
	case "darwin":
		goos = "Darwin"
	case "linux":
		goos = "Linux"
	default:
		return "", fmt.Errorf("unsupported upgrade platform: %s/%s", osName, arch)
	}
	switch arch {
	case "amd64", "arm64":
	default:
		return "", fmt.Errorf("unsupported upgrade platform: %s/%s", osName, arch)
	}
	return fmt.Sprintf("codex-switch_%s_%s.tar.gz", goos, arch), nil
}

func fetchRelease(ctx context.Context, client *http.Client, apiURL string) (release, error) {
	data, err := download(ctx, client, apiURL)
	if err != nil {
		return release{}, fmt.Errorf("fetch latest release: %w", err)
	}
	var rel release
	if err := json.Unmarshal(data, &rel); err != nil {
		return release{}, fmt.Errorf("parse latest release: %w", err)
	}
	if rel.TagName == "" {
		return release{}, fmt.Errorf("latest release response is missing tag_name")
	}
	return rel, nil
}

func download(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/octet-stream")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, fmt.Errorf("GET %s returned %s", url, response.Status)
	}
	return io.ReadAll(response.Body)
}

func findAsset(assets []asset, name string) (asset, bool) {
	for _, item := range assets {
		if item.Name == name && item.URL != "" {
			return item, true
		}
	}
	return asset{}, false
}

func checksumFor(checksums, assetName string) (string, error) {
	for _, line := range strings.Split(checksums, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == assetName {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("checksums.txt does not include %s", assetName)
}

func verifyChecksum(data []byte, expected string) error {
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if !strings.EqualFold(actual, expected) {
		return fmt.Errorf("checksum mismatch: got %s, want %s", actual, expected)
	}
	return nil
}

func extractCodexSwitch(archiveData []byte, destDir string) (string, error) {
	gzipReader, err := gzip.NewReader(bytes.NewReader(archiveData))
	if err != nil {
		return "", fmt.Errorf("open release archive: %w", err)
	}
	defer gzipReader.Close()

	tarReader := tar.NewReader(gzipReader)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read release archive: %w", err)
		}
		if filepath.Base(header.Name) != "codex-switch" || header.Typeflag != tar.TypeReg {
			continue
		}
		target := filepath.Join(destDir, "codex-switch")
		output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
		if err != nil {
			return "", fmt.Errorf("create extracted executable: %w", err)
		}
		if _, err := io.Copy(output, tarReader); err != nil {
			_ = output.Close()
			return "", fmt.Errorf("extract codex-switch: %w", err)
		}
		if err := output.Close(); err != nil {
			return "", fmt.Errorf("close extracted executable: %w", err)
		}
		return target, nil
	}
	return "", fmt.Errorf("release archive does not contain codex-switch")
}
