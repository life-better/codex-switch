package cockpit

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sclihuiming/codex-switch/internal/account"
	"github.com/sclihuiming/codex-switch/internal/fsutil"
)

const maxRecordSize int64 = 8 << 20

type Scanner struct {
	Source         string
	IncludeBackups bool
}

type Candidate struct {
	SourceID        string
	MaskedEmail     string
	Source          string
	TokenGeneration int64
	TokenUpdatedAt  time.Time

	snapshot snapshot
}

type snapshot struct {
	ID              string `json:"id"`
	Email           string `json:"email"`
	AccountID       string `json:"account_id"`
	TokenGeneration int64  `json:"token_generation"`
	TokenUpdatedAt  int64  `json:"token_updated_at"`
	Tokens          struct {
		AccessToken  string `json:"access_token"`
		IDToken      string `json:"id_token"`
		RefreshToken string `json:"refresh_token"`
	} `json:"tokens"`
}

func (s Scanner) Scan() ([]Candidate, error) {
	if err := requireDirectory(s.Source, "Cockpit source"); err != nil {
		return nil, err
	}
	candidates, err := scanCurrent(s.Source)
	if err != nil {
		return nil, err
	}
	if s.IncludeBackups {
		backups, err := scanBackups(s.Source)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, backups...)
	}
	candidates = deduplicate(candidates)
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].SourceID < candidates[j].SourceID
	})
	return candidates, nil
}

func (s Scanner) Import(toolRoot, sourceID, targetName string) (account.Account, error) {
	candidates, err := s.Scan()
	if err != nil {
		return account.Account{}, err
	}
	var selected *Candidate
	for i := range candidates {
		if candidates[i].SourceID == sourceID {
			selected = &candidates[i]
			break
		}
	}
	if selected == nil {
		return account.Account{}, fmt.Errorf("Cockpit source id %q not found", sourceID)
	}
	if selected.snapshot.AccountID == "" {
		return account.Account{}, fmt.Errorf("Cockpit source id %q has no required account_id", sourceID)
	}
	target, err := (account.Store{Root: toolRoot}).Create(targetName)
	if err != nil {
		return account.Account{}, err
	}
	auth := struct {
		APIKey *string `json:"OPENAI_API_KEY"`
		Tokens struct {
			IDToken      string `json:"id_token"`
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
			AccountID    string `json:"account_id"`
		} `json:"tokens"`
		LastRefresh string `json:"last_refresh"`
	}{LastRefresh: selected.TokenUpdatedAt.Format(time.RFC3339)}
	auth.Tokens.IDToken = selected.snapshot.Tokens.IDToken
	auth.Tokens.AccessToken = selected.snapshot.Tokens.AccessToken
	auth.Tokens.RefreshToken = selected.snapshot.Tokens.RefreshToken
	auth.Tokens.AccountID = selected.snapshot.AccountID
	data, err := json.MarshalIndent(auth, "", "  ")
	if err != nil {
		os.RemoveAll(filepath.Dir(target.Home))
		return account.Account{}, fmt.Errorf("encode Codex credentials: %w", err)
	}
	data = append(data, '\n')
	if err := fsutil.AtomicWrite(filepath.Join(target.Home, "auth.json"), data, 0o600); err != nil {
		os.RemoveAll(filepath.Dir(target.Home))
		return account.Account{}, fmt.Errorf("write imported Codex credentials: %w", err)
	}
	target.Authenticated = true
	return target, nil
}

func scanCurrent(source string) ([]Candidate, error) {
	dir := filepath.Join(source, "codex_accounts")
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Candidate{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect Cockpit account directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("refusing symbolic link account directory %s", dir)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("Cockpit account path is not a directory: %s", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read Cockpit account directory: %w", err)
	}
	var candidates []Candidate
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "codex_") || !strings.HasSuffix(name, ".json") {
			continue
		}
		candidate, err := readCandidate(filepath.Join(dir, name), "current")
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
	}
	return candidates, nil
}

func readCandidate(path, source string) (Candidate, error) {
	data, err := readRegularFile(path)
	if err != nil {
		return Candidate{}, err
	}
	return parseCandidate(data, path, source)
}

func parseCandidate(data []byte, path, source string) (Candidate, error) {
	var value snapshot
	if err := json.Unmarshal(data, &value); err != nil {
		return Candidate{}, fmt.Errorf("parse Cockpit record %s: %w", path, err)
	}
	if err := validate(value); err != nil {
		return Candidate{}, fmt.Errorf("Cockpit record %s: %w", path, err)
	}
	return Candidate{
		SourceID:        value.ID,
		MaskedEmail:     maskEmail(value.Email),
		Source:          source,
		TokenGeneration: value.TokenGeneration,
		TokenUpdatedAt:  time.Unix(value.TokenUpdatedAt, 0).UTC(),
		snapshot:        value,
	}, nil
}

func validate(value snapshot) error {
	if value.ID == "" || value.Email == "" || value.TokenUpdatedAt <= 0 || value.Tokens.AccessToken == "" ||
		value.Tokens.IDToken == "" || value.Tokens.RefreshToken == "" {
		return fmt.Errorf("required credential fields are missing")
	}
	return nil
}

func scanBackups(source string) ([]Candidate, error) {
	dir := filepath.Join(source, "backups")
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Candidate{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect Cockpit backup directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("refusing symbolic link backup directory %s", dir)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("Cockpit backup path is not a directory: %s", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read Cockpit backup directory: %w", err)
	}
	var candidates []Candidate
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".zip") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if info, err := os.Lstat(path); err != nil {
			return nil, err
		} else if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symbolic link Cockpit backup %s", path)
		}
		reader, err := zip.OpenReader(path)
		if err != nil {
			return nil, fmt.Errorf("open Cockpit backup %s: %w", path, err)
		}
		for _, member := range reader.File {
			if member.Name != "accounts/codex.json" {
				continue
			}
			if member.UncompressedSize64 > uint64(maxRecordSize) {
				reader.Close()
				return nil, fmt.Errorf("Cockpit backup member exceeds size limit: %s", path)
			}
			stream, err := member.Open()
			if err != nil {
				reader.Close()
				return nil, err
			}
			data, err := io.ReadAll(io.LimitReader(stream, maxRecordSize+1))
			stream.Close()
			if err != nil {
				reader.Close()
				return nil, fmt.Errorf("read Cockpit backup member %s: %w", path, err)
			}
			if int64(len(data)) > maxRecordSize {
				reader.Close()
				return nil, fmt.Errorf("Cockpit backup member exceeds size limit: %s", path)
			}
			var values []json.RawMessage
			if err := json.Unmarshal(data, &values); err != nil {
				reader.Close()
				return nil, fmt.Errorf("parse Cockpit backup records %s: %w", path, err)
			}
			for i, raw := range values {
				candidate, err := parseCandidate(raw, fmt.Sprintf("%s#%d", path, i), entry.Name())
				if err != nil {
					reader.Close()
					return nil, err
				}
				candidates = append(candidates, candidate)
			}
		}
		if err := reader.Close(); err != nil {
			return nil, err
		}
	}
	return candidates, nil
}

func deduplicate(candidates []Candidate) []Candidate {
	selected := make(map[string]Candidate)
	for _, candidate := range candidates {
		key := candidate.snapshot.AccountID
		if key == "" {
			key = candidate.SourceID
		}
		existing, ok := selected[key]
		if !ok || newer(candidate, existing) {
			selected[key] = candidate
		}
	}
	result := make([]Candidate, 0, len(selected))
	for _, candidate := range selected {
		result = append(result, candidate)
	}
	return result
}

func newer(candidate, existing Candidate) bool {
	if candidate.TokenGeneration != existing.TokenGeneration {
		return candidate.TokenGeneration > existing.TokenGeneration
	}
	if !candidate.TokenUpdatedAt.Equal(existing.TokenUpdatedAt) {
		return candidate.TokenUpdatedAt.After(existing.TokenUpdatedAt)
	}
	return candidate.Source == "current" && existing.Source != "current"
}

func requireDirectory(path, label string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect %s: %w", label, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing symbolic link %s %s", label, path)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory: %s", label, path)
	}
	return nil
}

func readRegularFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("inspect Cockpit record %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("refusing symbolic link Cockpit record %s", path)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Cockpit record is not a regular file: %s", path)
	}
	if info.Size() > maxRecordSize {
		return nil, fmt.Errorf("Cockpit record exceeds size limit: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read Cockpit record %s: %w", path, err)
	}
	return data, nil
}

func maskEmail(email string) string {
	parts := strings.SplitN(email, "@", 2)
	if len(parts) != 2 || parts[0] == "" {
		return "***"
	}
	return string([]rune(parts[0])[0]) + "***@" + parts[1]
}
