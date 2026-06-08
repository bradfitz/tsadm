package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type tailnetProfile struct {
	Tailnet       string `json:"tailnet"`
	Key           string `json:"key,omitempty"`
	APIKey        string `json:"apiKey,omitempty"`
	BearerToken   string `json:"bearerToken,omitempty"`
	OAuthClientID string `json:"oauthClientID,omitempty"`
	OAuthSecret   string `json:"oauthSecret,omitempty"`
	BaseURL       string `json:"baseURL,omitempty"`
}

type namedTailnetProfile struct {
	Alias   string
	Default bool
	Profile tailnetProfile
}

type tailnetProfileListEntry struct {
	Alias      string `json:"alias"`
	Default    bool   `json:"default"`
	Tailnet    string `json:"tailnet"`
	Auth       string `json:"auth,omitempty"`
	Credential string `json:"credential,omitempty"`
}

type profileResolutionOptions struct {
	tailnetSet     bool
	apiKeySet      bool
	bearerTokenSet bool
	baseURLSet     bool
}

func runConfig(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) (string, bool), cfg config, client *http.Client) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm config add-tailnet|list-tailnets|set-default-tailnet|check")
	}
	switch args[0] {
	case "add-tailnet":
		fs := newLeafFlagSet("config add-tailnet")
		bearer := fs.Bool("bearer-token", false, "store credential as an OAuth bearer token")
		check := fs.Bool("check", true, "check credentials before saving")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() > 3 {
			return errors.New("usage: tsadm config add-tailnet [--bearer-token] [--check=false] [<alias> [<tailnet> [<credential>]]]")
		}
		alias, tailnet, credential, err := readTailnetProfileArgs(stdin, stderr, fs.Args())
		if err != nil {
			return err
		}
		profile := tailnetProfile{Tailnet: tailnet}
		if isOAuthClientSecret(credential) {
			profile.OAuthSecret = credential
		} else if *bearer {
			profile.BearerToken = credential
		} else {
			profile.APIKey = credential
		}
		if *check {
			if err := checkTailnetProfile(ctx, cfg, profile, client); err != nil {
				return err
			}
		}
		if err := writeTailnetProfile(getenv, alias, profile); err != nil {
			return err
		}
		if err := writeFirstTailnetDefaultHint(getenv, stderr, alias); err != nil {
			return err
		}
		return writeOK(stdout)
	case "list-tailnets":
		jsonOut, rest, err := parseJSONLeaf("config list-tailnets", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 0 {
			return errors.New("usage: tsadm config list-tailnets [--json]")
		}
		profiles, err := listTailnetProfiles(getenv)
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, tailnetProfileListEntries(profiles))
		}
		return writeTailnetProfileList(stdout, profiles)
	case "set-default-tailnet":
		if len(args) != 2 {
			return errors.New("usage: tsadm config set-default-tailnet <alias>")
		}
		if err := setDefaultTailnetProfile(getenv, args[1]); err != nil {
			return err
		}
		return writeOK(stdout)
	case "check":
		if len(args) > 2 {
			return errors.New("usage: tsadm config check [<alias>]")
		}
		var profile tailnetProfile
		var ok bool
		var err error
		if len(args) == 2 {
			profile, ok, err = readTailnetProfile(getenv, args[1])
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("unknown tailnet alias %q", args[1])
			}
		} else if cfg.tailnet != "" {
			profile, ok, err = readTailnetProfile(getenv, cfg.tailnet)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("unknown tailnet alias %q", cfg.tailnet)
			}
		} else {
			profile, ok, err = readDefaultTailnetProfile(getenv)
			if err != nil {
				return err
			}
			if !ok {
				return errors.New("no default tailnet; run tsadm config set-default-tailnet <alias>")
			}
		}
		if err := checkTailnetProfile(ctx, cfg, profile, client); err != nil {
			return err
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown config command %q", args[0])
	}
}

func checkTailnetProfile(ctx context.Context, base config, profile tailnetProfile, client *http.Client) error {
	cfg := base
	cfg.tailnet = profile.Tailnet
	cfg.apiKey = profile.APIKey
	cfg.bearerToken = profile.BearerToken
	cfg.oauthClientID = profile.OAuthClientID
	cfg.oauthSecret = profile.OAuthSecret
	if profile.BaseURL != "" {
		cfg.baseURL = strings.TrimRight(profile.BaseURL, "/")
	}
	var err error
	if cfg.apiKey, err = resolveSecretValue(cfg.apiKey); err != nil {
		return fmt.Errorf("api key: %w", err)
	}
	if cfg.bearerToken, err = resolveSecretValue(cfg.bearerToken); err != nil {
		return fmt.Errorf("bearer token: %w", err)
	}
	if cfg.oauthSecret, err = resolveSecretValue(cfg.oauthSecret); err != nil {
		return fmt.Errorf("OAuth client secret: %w", err)
	}
	cfg.apiKey, cfg.bearerToken, cfg.oauthClientID, cfg.oauthSecret = normalizeCredentials(cfg.apiKey, cfg.bearerToken, cfg.oauthClientID, cfg.oauthSecret)
	api, err := newAPIClient(cfg, client)
	if err != nil {
		return err
	}
	if cfg.oauthSecret != "" && cfg.oauthClientID != "" {
		if _, err := api.client.Keys().Get(ctx, cfg.oauthClientID); err != nil {
			return fmt.Errorf("check tailnet %q: %w", cfg.tailnet, err)
		}
		return nil
	}
	if _, err := api.client.Devices().List(ctx); err != nil {
		return fmt.Errorf("check tailnet %q: %w", cfg.tailnet, err)
	}
	return nil
}

func writeFirstTailnetDefaultHint(getenv func(string) (string, bool), stderr io.Writer, alias string) error {
	profiles, err := listTailnetProfiles(getenv)
	if err != nil {
		return err
	}
	if len(profiles) != 1 || profiles[0].Default {
		return nil
	}
	_, err = fmt.Fprintf(stderr, "\nTo make this tailnet the default, run:\n  tsadm config set-default-tailnet %s\n", alias)
	return err
}

func tailnetProfileCredentialHint(getenv func(string) (string, bool)) string {
	profiles, err := listTailnetProfiles(getenv)
	if err != nil || len(profiles) == 0 {
		return ""
	}
	aliases := make([]string, 0, len(profiles))
	for _, profile := range profiles {
		aliases = append(aliases, profile.Alias)
	}
	if len(aliases) == 1 {
		return fmt.Sprintf("configured tailnet alias is %s; use --tailnet=%s to select it, or run: tsadm config set-default-tailnet %s", aliases[0], aliases[0], aliases[0])
	}
	return fmt.Sprintf("configured tailnet aliases are %s; use --tailnet={%s} to select one, or run: tsadm config set-default-tailnet <alias>", strings.Join(aliases, ", "), strings.Join(aliases, "|"))
}

func readTailnetProfileArgs(stdin io.Reader, stderr io.Writer, args []string) (alias, tailnet, credential string, err error) {
	if len(args) > 0 {
		alias = args[0]
	}
	if len(args) > 1 {
		tailnet = args[1]
	}
	if len(args) > 2 {
		credential = args[2]
	}
	reader := bufio.NewReader(stdin)
	if alias == "" {
		alias, err = promptLine(reader, stderr, "Alias: ")
		if err != nil {
			return "", "", "", err
		}
	}
	if tailnet == "" {
		tailnet, err = promptLine(reader, stderr, "Tailnet: ")
		if err != nil {
			return "", "", "", err
		}
	}
	if credential == "" {
		credential, err = promptLine(reader, stderr, "Credential: ")
		if err != nil {
			return "", "", "", err
		}
	}
	if alias == "" {
		return "", "", "", errors.New("missing alias")
	}
	if tailnet == "" {
		return "", "", "", errors.New("missing tailnet")
	}
	if credential == "" {
		return "", "", "", errors.New("missing credential")
	}
	return alias, tailnet, credential, nil
}

func promptLine(reader *bufio.Reader, stderr io.Writer, prompt string) (string, error) {
	if _, err := fmt.Fprint(stderr, prompt); err != nil {
		return "", err
	}
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if err == io.EOF && line == "" {
		return "", io.ErrUnexpectedEOF
	}
	return strings.TrimSpace(line), nil
}

func applyDiskConfig(cfg *config, getenv func(string) (string, bool), opts profileResolutionOptions) error {
	var profile tailnetProfile
	var ok bool
	var err error
	if opts.tailnetSet {
		profile, ok, err = readTailnetProfile(getenv, cfg.tailnet)
	} else {
		profile, ok, err = readDefaultTailnetProfile(getenv)
	}
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	if profile.Tailnet != "" {
		cfg.tailnet = profile.Tailnet
	}
	if !opts.apiKeySet && profile.APIKey != "" {
		cfg.apiKey = profile.APIKey
	}
	if !opts.bearerTokenSet && profile.BearerToken != "" {
		cfg.bearerToken = profile.BearerToken
	}
	if !opts.apiKeySet && !opts.bearerTokenSet && profile.OAuthSecret != "" {
		cfg.oauthClientID = profile.OAuthClientID
		cfg.oauthSecret = profile.OAuthSecret
	}
	if !opts.baseURLSet && profile.BaseURL != "" {
		cfg.baseURL = strings.TrimRight(profile.BaseURL, "/")
	}
	return nil
}

func tsadmConfigDir(getenv func(string) (string, bool)) (string, error) {
	if dir, ok := getenv("TSADM_CONFIG_DIR"); ok && dir != "" {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "tsadm"), nil
}

func tailnetProfilePath(getenv func(string) (string, bool), alias string) (string, error) {
	if err := validateTailnetAlias(alias); err != nil {
		return "", err
	}
	dir, err := tsadmConfigDir(getenv)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, alias), nil
}

func validateTailnetAlias(alias string) error {
	if alias == "" {
		return errors.New("empty tailnet alias")
	}
	if alias == "default" {
		return errors.New(`tailnet alias "default" is reserved`)
	}
	if strings.ContainsAny(alias, `/\`) || alias == "." || alias == ".." {
		return fmt.Errorf("invalid tailnet alias %q", alias)
	}
	return nil
}

func readTailnetProfile(getenv func(string) (string, bool), alias string) (tailnetProfile, bool, error) {
	path, err := tailnetProfilePath(getenv, alias)
	if err != nil {
		return tailnetProfile{}, false, nil
	}
	return readTailnetProfileFile(path)
}

func readDefaultTailnetProfile(getenv func(string) (string, bool)) (tailnetProfile, bool, error) {
	dir, err := tsadmConfigDir(getenv)
	if err != nil {
		return tailnetProfile{}, false, err
	}
	return readTailnetProfileFile(filepath.Join(dir, "default"))
}

func readTailnetProfileFile(path string) (tailnetProfile, bool, error) {
	body, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return tailnetProfile{}, false, nil
	}
	if err != nil {
		return tailnetProfile{}, false, err
	}
	var profile tailnetProfile
	if err := json.Unmarshal(body, &profile); err != nil {
		return tailnetProfile{}, false, err
	}
	profile.normalizeCredentials()
	if profile.Tailnet == "" {
		return tailnetProfile{}, false, fmt.Errorf("%s: missing tailnet", path)
	}
	return profile, true, nil
}

func writeTailnetProfile(getenv func(string) (string, bool), alias string, profile tailnetProfile) error {
	if profile.Tailnet == "" {
		return errors.New("missing tailnet")
	}
	profile.Key = ""
	profile.normalizeCredentials()
	if profile.APIKey == "" && profile.BearerToken == "" && profile.OAuthSecret == "" {
		return errors.New("missing credential")
	}
	path, err := tailnetProfilePath(getenv, alias)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	body, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	return os.WriteFile(path, body, 0600)
}

func (profile *tailnetProfile) normalizeCredentials() {
	profile.APIKey, profile.BearerToken, profile.OAuthClientID, profile.OAuthSecret = normalizeCredentials(profile.APIKey, profile.BearerToken, profile.OAuthClientID, firstNonEmpty(profile.OAuthSecret, profile.Key))
	profile.Key = ""
}

func normalizeCredentials(apiKey, bearerToken, oauthClientID, oauthSecret string) (string, string, string, string) {
	if oauthSecret == "" && isOAuthClientSecret(apiKey) {
		oauthSecret = apiKey
		apiKey = ""
	}
	if oauthSecret == "" && isOAuthClientSecret(bearerToken) {
		oauthSecret = bearerToken
		bearerToken = ""
	}
	if oauthClientID == "" && oauthSecret != "" {
		if id, ok := oauthClientIDFromSecret(oauthSecret); ok {
			oauthClientID = id
		}
	}
	return apiKey, bearerToken, oauthClientID, oauthSecret
}

func isOAuthClientSecret(credential string) bool {
	return strings.HasPrefix(credential, "tskey-client-")
}

func oauthClientIDFromSecret(secret string) (string, bool) {
	rest, ok := strings.CutPrefix(secret, "tskey-client-")
	if !ok {
		return "", false
	}
	id, _, ok := strings.Cut(rest, "-")
	return id, ok && id != ""
}

func setDefaultTailnetProfile(getenv func(string) (string, bool), alias string) error {
	path, err := tailnetProfilePath(getenv, alias)
	if err != nil {
		return err
	}
	if _, ok, err := readTailnetProfileFile(path); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("unknown tailnet alias %q", alias)
	}
	defaultPath := filepath.Join(filepath.Dir(path), "default")
	tmpPath := defaultPath + ".tmp"
	if err := os.Remove(tmpPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Symlink(alias, tmpPath); err != nil {
		return err
	}
	return os.Rename(tmpPath, defaultPath)
}

func listTailnetProfiles(getenv func(string) (string, bool)) ([]namedTailnetProfile, error) {
	dir, err := tsadmConfigDir(getenv)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defaultAlias := ""
	if target, err := os.Readlink(filepath.Join(dir, "default")); err == nil {
		defaultAlias = target
	}
	var profiles []namedTailnetProfile
	for _, entry := range entries {
		name := entry.Name()
		if name == "default" || strings.HasPrefix(name, ".") || entry.IsDir() {
			continue
		}
		if err := validateTailnetAlias(name); err != nil {
			continue
		}
		profile, ok, err := readTailnetProfileFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		profiles = append(profiles, namedTailnetProfile{
			Alias:   name,
			Default: name == defaultAlias,
			Profile: profile,
		})
	}
	sort.Slice(profiles, func(i, j int) bool {
		return profiles[i].Alias < profiles[j].Alias
	})
	return profiles, nil
}

func writeTailnetProfileList(w io.Writer, profiles []namedTailnetProfile) error {
	entries := tailnetProfileListEntries(profiles)
	rows := make([][]string, 0, len(profiles))
	for _, entry := range entries {
		rows = append(rows, []string{
			entry.Alias,
			yesNo(entry.Default),
			entry.Tailnet,
			entry.Auth,
			entry.Credential,
		})
	}
	return writeTable(w, []string{"ALIAS", "DEFAULT", "TAILNET", "AUTH", "CREDENTIAL"}, rows)
}

func tailnetProfileListEntries(profiles []namedTailnetProfile) []tailnetProfileListEntry {
	entries := make([]tailnetProfileListEntry, 0, len(profiles))
	for _, p := range profiles {
		authType, authRef := profileAuthSummary(p.Profile)
		entries = append(entries, tailnetProfileListEntry{
			Alias:      p.Alias,
			Default:    p.Default,
			Tailnet:    p.Profile.Tailnet,
			Auth:       authType,
			Credential: authRef,
		})
	}
	return entries
}

func profileAuthSummary(profile tailnetProfile) (string, string) {
	switch {
	case profile.APIKey != "":
		return "api-key", credentialSummary(profile.APIKey)
	case profile.BearerToken != "":
		return "bearer-token", credentialSummary(profile.BearerToken)
	case profile.OAuthSecret != "":
		return "oauth-client", credentialSummary(profile.OAuthSecret)
	default:
		return "", ""
	}
}

func credentialSummary(v string) string {
	if strings.HasPrefix(v, "file:") {
		return v
	}
	return "(stored)"
}
