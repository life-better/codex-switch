package localimport

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sclihuiming/codex-switch/internal/account"
	"github.com/sclihuiming/codex-switch/internal/fsutil"
)

const maxAuthSize int64 = 8 << 20

type Scanner struct {
	Source string
}

type Summary struct {
	Source           string
	AuthPath         string
	Mode             string
	Private          bool
	TokensPresent    bool
	AccountIDPresent bool
	Recommendation   string
}

type authFile struct {
	Tokens struct {
		IDToken      string `json:"id_token"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		AccountID    string `json:"account_id"`
	} `json:"tokens"`
}

func (s Scanner) Scan() (Summary, error) {
	source := s.Source
	if source == "" {
		source = defaultSource()
	}
	data, mode, private, err := readAuth(source)
	if err != nil {
		return Summary{}, err
	}
	if err := validate(data); err != nil {
		return Summary{}, err
	}
	recommendation := "importable"
	if !private {
		recommendation = "importable, but source auth.json is not private"
	}
	return Summary{
		Source:           source,
		AuthPath:         filepath.Join(source, "auth.json"),
		Mode:             mode,
		Private:          private,
		TokensPresent:    true,
		AccountIDPresent: true,
		Recommendation:   recommendation,
	}, nil
}

func (s Scanner) Import(toolRoot, targetName string) (account.Account, error) {
	source := s.Source
	if source == "" {
		source = defaultSource()
	}
	data, _, _, err := readAuth(source)
	if err != nil {
		return account.Account{}, err
	}
	if err := validate(data); err != nil {
		return account.Account{}, err
	}
	target, err := (account.Store{Root: toolRoot}).Create(targetName)
	if err != nil {
		return account.Account{}, err
	}
	if err := fsutil.AtomicWrite(filepath.Join(target.Home, "auth.json"), ensureTrailingNewline(data), 0o600); err != nil {
		os.RemoveAll(filepath.Dir(target.Home))
		return account.Account{}, fmt.Errorf("write imported local credentials: %w", err)
	}
	target.Authenticated = true
	return target, nil
}

func (s Summary) String() string {
	tokens := "missing"
	if s.TokensPresent {
		tokens = "present"
	}
	accountID := "missing"
	if s.AccountIDPresent {
		accountID = "present"
	}
	auth := "missing"
	if s.Mode != "" {
		auth = "exists, mode " + s.Mode
	}
	return fmt.Sprintf("source: %s\nauth.json: %s\ntokens: %s\naccount_id: %s\nrecommendation: %s\n",
		s.Source, auth, tokens, accountID, s.Recommendation)
}

func readAuth(source string) ([]byte, string, bool, error) {
	info, err := os.Lstat(source)
	if err != nil {
		return nil, "", false, fmt.Errorf("inspect local Codex source: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, "", false, fmt.Errorf("refusing symbolic link local Codex source %s", source)
	}
	if !info.IsDir() {
		return nil, "", false, fmt.Errorf("local Codex source is not a directory: %s", source)
	}
	path := filepath.Join(source, "auth.json")
	authInfo, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, "", false, fmt.Errorf("local Codex auth.json not found: %s", path)
		}
		return nil, "", false, fmt.Errorf("inspect local Codex auth.json: %w", err)
	}
	if authInfo.Mode()&os.ModeSymlink != 0 {
		return nil, "", false, fmt.Errorf("refusing symbolic link local Codex auth.json %s", path)
	}
	if !authInfo.Mode().IsRegular() {
		return nil, "", false, fmt.Errorf("local Codex auth.json is not a regular file: %s", path)
	}
	if authInfo.Size() > maxAuthSize {
		return nil, "", false, fmt.Errorf("local Codex auth.json exceeds size limit: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", false, fmt.Errorf("read local Codex auth.json: %w", err)
	}
	mode := authInfo.Mode().Perm()
	return data, fmt.Sprintf("%04o", mode), mode&0o077 == 0, nil
}

func validate(data []byte) error {
	var auth authFile
	if err := json.Unmarshal(data, &auth); err != nil {
		return fmt.Errorf("parse local Codex auth.json: %w", err)
	}
	if auth.Tokens.IDToken == "" || auth.Tokens.AccessToken == "" ||
		auth.Tokens.RefreshToken == "" || auth.Tokens.AccountID == "" {
		return fmt.Errorf("local Codex auth.json: required token fields are missing")
	}
	return nil
}

func defaultSource() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".codex"
	}
	return filepath.Join(home, ".codex")
}

func ensureTrailingNewline(data []byte) []byte {
	if len(data) > 0 && data[len(data)-1] == '\n' {
		return data
	}
	result := make([]byte, 0, len(data)+1)
	result = append(result, data...)
	return append(result, '\n')
}
