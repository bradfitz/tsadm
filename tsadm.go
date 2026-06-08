package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	tsclient "tailscale.com/client/tailscale/v2"
)

const defaultBaseURL = "https://api.tailscale.com"

type config struct {
	tailnet        string
	apiKey         string
	bearerToken    string
	oauthClientID  string
	oauthSecret    string
	baseURL        string
	credentialHint string
}

func main() {
	if err := runWithInput(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.LookupEnv, http.DefaultClient); err != nil {
		fmt.Fprintf(os.Stderr, "tsadm: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) (string, bool), client *http.Client) error {
	return runWithInput(ctx, args, strings.NewReader(""), stdout, stderr, getenv, client)
}

func runWithInput(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) (string, bool), client *http.Client) error {
	cfg, rest, err := parseGlobalFlags(args, getenv)
	if err != nil {
		return err
	}
	if len(rest) == 0 {
		usage(stderr)
		return errors.New("missing command")
	}
	switch rest[0] {
	case "policy":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runPolicy(ctx, api, rest[1:], stdout)
	case "device", "devices":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runDevice(ctx, api, rest[1:], stdout)
	case "key", "keys":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runKeys(ctx, api, rest[1:], stdout)
	case "dns":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runDNS(ctx, api, rest[1:], stdout)
	case "user", "users":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runUsers(ctx, api, rest[0], rest[1:], stdout)
	case "user-invite", "user-invites":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runUserInvites(ctx, api, rest[0], rest[1:], stdout)
	case "device-invite", "device-invites":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runDeviceInvites(ctx, api, rest[1:], stdout)
	case "setting", "settings":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runSettings(ctx, api, rest[0], rest[1:], stdout)
	case "contact", "contacts":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runContacts(ctx, api, rest[0], rest[1:], stdout)
	case "webhook", "webhooks":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runWebhooks(ctx, api, rest[0], rest[1:], stdout)
	case "service", "services":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runServices(ctx, api, rest[0], rest[1:], stdout)
	case "posture":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runPosture(ctx, api, rest[1:], stdout)
	case "logs":
		api, err := newAPIClient(cfg, client)
		if err != nil {
			return err
		}
		return runLogs(ctx, api, rest[1:], stdout)
	case "config":
		return runConfig(ctx, rest[1:], stdin, stdout, stderr, getenv, cfg, client)
	case "help", "-h", "--help":
		usage(stdout)
		return nil
	default:
		usage(stderr)
		return fmt.Errorf("unknown command %q", rest[0])
	}
}

func parseGlobalFlags(args []string, getenv func(string) (string, bool)) (config, []string, error) {
	var cfg config
	cfg.tailnet = envFirst(getenv, "TAILNET")
	cfg.apiKey = envFirst(getenv, "TAILSCALE_API_KEY", "TSADM_API_KEY")
	cfg.bearerToken = envFirst(getenv, "TAILSCALE_ACCESS_TOKEN", "TSADM_BEARER_TOKEN")
	cfg.baseURL = defaultBaseURL

	fs := flag.NewFlagSet("tsadm", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&cfg.tailnet, "tailnet", cfg.tailnet, "tailnet name or ID")
	fs.StringVar(&cfg.apiKey, "api-key", cfg.apiKey, "Tailscale API key")
	fs.StringVar(&cfg.bearerToken, "bearer-token", cfg.bearerToken, "OAuth bearer token")
	fs.StringVar(&cfg.baseURL, "base-url", cfg.baseURL, "Tailscale API base URL")
	if err := fs.Parse(args); err != nil {
		return cfg, nil, err
	}
	rest := fs.Args()
	cfg.baseURL = strings.TrimRight(cfg.baseURL, "/")
	if len(rest) > 0 && rest[0] == "config" {
		return cfg, rest, nil
	}
	visited := map[string]bool{}
	fs.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})
	if err := applyDiskConfig(&cfg, getenv, profileResolutionOptions{
		tailnetSet:     visited["tailnet"] || envFirst(getenv, "TAILNET") != "",
		apiKeySet:      visited["api-key"] || envFirst(getenv, "TAILSCALE_API_KEY", "TSADM_API_KEY") != "",
		bearerTokenSet: visited["bearer-token"] || envFirst(getenv, "TAILSCALE_ACCESS_TOKEN", "TSADM_BEARER_TOKEN") != "",
		baseURLSet:     visited["base-url"],
	}); err != nil {
		return cfg, nil, err
	}
	cfg.credentialHint = tailnetProfileCredentialHint(getenv)
	var err error
	if cfg.apiKey, err = resolveSecretValue(cfg.apiKey); err != nil {
		return cfg, nil, fmt.Errorf("api key: %w", err)
	}
	if cfg.bearerToken, err = resolveSecretValue(cfg.bearerToken); err != nil {
		return cfg, nil, fmt.Errorf("bearer token: %w", err)
	}
	if cfg.oauthSecret, err = resolveSecretValue(cfg.oauthSecret); err != nil {
		return cfg, nil, fmt.Errorf("OAuth client secret: %w", err)
	}
	cfg.apiKey, cfg.bearerToken, cfg.oauthClientID, cfg.oauthSecret = normalizeCredentials(cfg.apiKey, cfg.bearerToken, cfg.oauthClientID, cfg.oauthSecret)
	return cfg, rest, nil
}

func envFirst(getenv func(string) (string, bool), names ...string) string {
	for _, name := range names {
		if v, ok := getenv(name); ok && v != "" {
			return v
		}
	}
	return ""
}

func resolveSecretValue(v string) (string, error) {
	path, ok := strings.CutPrefix(v, "file:")
	if !ok {
		return v, nil
	}
	if path == "" {
		return "", errors.New("empty file path")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

type apiClient struct {
	client *tsclient.Client
	base   *url.URL
	http   *http.Client
	cfg    config
}

func newAPIClient(cfg config, httpClient *http.Client) (*apiClient, error) {
	if cfg.baseURL == "" {
		return nil, errors.New("missing API base URL")
	}
	if cfg.apiKey == "" && cfg.bearerToken == "" && cfg.oauthSecret == "" {
		msg := "missing credentials; set --api-key, --bearer-token, $TAILSCALE_API_KEY, or $TAILSCALE_ACCESS_TOKEN"
		if cfg.credentialHint != "" {
			msg += "; " + cfg.credentialHint
		}
		return nil, errors.New(msg)
	}
	if cfg.oauthSecret != "" {
		token, err := exchangeOAuthClientToken(context.Background(), cfg, httpClient)
		if err != nil {
			return nil, err
		}
		cfg.bearerToken = token
		cfg.apiKey = ""
	}
	baseURL, err := parseClientBaseURL(cfg.baseURL)
	if err != nil {
		return nil, err
	}
	client := &tsclient.Client{
		BaseURL:   baseURL,
		UserAgent: "tsadm",
		APIKey:    cfg.apiKey,
		Tailnet:   cfg.tailnet,
		HTTP:      httpClient,
	}
	if cfg.bearerToken != "" {
		client.Auth = bearerAuth{token: cfg.bearerToken}
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &apiClient{client: client, base: baseURL, http: httpClient, cfg: cfg}, nil
}

func exchangeOAuthClientToken(ctx context.Context, cfg config, httpClient *http.Client) (string, error) {
	if cfg.oauthClientID == "" {
		id, ok := oauthClientIDFromSecret(cfg.oauthSecret)
		if !ok {
			return "", errors.New("OAuth client secret requires an OAuth client ID")
		}
		cfg.oauthClientID = id
	}
	baseURL, err := parseClientBaseURL(cfg.baseURL)
	if err != nil {
		return "", err
	}
	tokenURL := *baseURL
	tokenURL = *tokenURL.JoinPath("api", "v2", "oauth", "token")
	form := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {cfg.oauthClientID},
		"client_secret": {cfg.oauthSecret},
	}
	req, err := http.NewRequestWithContext(ctx, "POST", tokenURL.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "tsadm")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", fmt.Errorf("OAuth token exchange: %s: %s", res.Status, strings.TrimSpace(string(body)))
	}
	var token struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	if err := json.Unmarshal(body, &token); err != nil {
		return "", err
	}
	if token.AccessToken == "" {
		return "", errors.New("OAuth token exchange: missing access_token")
	}
	if token.TokenType != "" && !strings.EqualFold(token.TokenType, "Bearer") {
		return "", fmt.Errorf("OAuth token exchange: unsupported token_type %q", token.TokenType)
	}
	return token.AccessToken, nil
}

func (api *apiClient) doJSON(ctx context.Context, method string, path []string, body any, out any) error {
	u := *api.base
	parts := append([]string{"api", "v2"}, path...)
	u = *u.JoinPath(parts...)

	var bodyReader io.Reader
	if body != nil {
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "tsadm")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if api.cfg.bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+api.cfg.bearerToken)
	} else {
		req.SetBasicAuth(api.cfg.apiKey, "")
	}

	res, err := api.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	resBody, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var apiErr struct {
			Message string `json:"message"`
		}
		if err := json.Unmarshal(resBody, &apiErr); err == nil && apiErr.Message != "" {
			return errors.New(apiErr.Message)
		}
		msg := strings.TrimSpace(string(resBody))
		if msg == "" {
			msg = res.Status
		}
		return fmt.Errorf("%s %s: %s", method, u.Path, msg)
	}
	if out == nil || len(resBody) == 0 {
		return nil
	}
	return json.Unmarshal(resBody, out)
}

func parseClientBaseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil {
		return nil, err
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid base URL %q", raw)
	}
	if u.Path == "/api/v2" {
		u.Path = ""
	}
	return u, nil
}

type bearerAuth struct {
	token string
}

func (a bearerAuth) HTTPClient(orig *http.Client, _ string) *http.Client {
	if orig == nil {
		orig = http.DefaultClient
	}
	cp := *orig
	cp.Transport = bearerTransport{
		token: a.token,
		base:  orig.Transport,
	}
	return &cp
}

type bearerTransport struct {
	token string
	base  http.RoundTripper
}

func (t bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+t.token)
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}

func usage(w io.Writer) {
	fmt.Fprint(w, `usage:
  tsadm [flags] policy get [--json]
  tsadm [flags] policy set [--from-file=file]
  tsadm [flags] policy validate [--from-file=file]
  tsadm [flags] device list [--all] [--json]
  tsadm [flags] device get [--all] [--json] <device-id>
  tsadm [flags] key list [--user-only] [--json]
  tsadm [flags] dns nameservers list [--json]
  tsadm [flags] user list [--json]
  tsadm [flags] user-invite list [--json]
  tsadm [flags] device-invite get [--json] <invite-id>
  tsadm [flags] setting get [--json]
  tsadm [flags] contact get [--json]
  tsadm [flags] webhook list [--json]
  tsadm [flags] service list [--json]
  tsadm config add-tailnet [--bearer-token] [--check=false] [<alias> [<tailnet> [<credential>]]]
  tsadm config list-tailnets [--json]
  tsadm config set-default-tailnet <alias>
  tsadm config check [<alias>]

flags:
  --tailnet=<tailnet>        defaults to $TAILNET, then tsadm config default
  --api-key=<key>            defaults to $TAILSCALE_API_KEY; file:<path> reads from a file
  --bearer-token=<token>     defaults to $TAILSCALE_ACCESS_TOKEN; file:<path> reads from a file
  --base-url=<url>           defaults to https://api.tailscale.com
`)
}
