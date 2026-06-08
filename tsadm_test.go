package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPolicyGet(t *testing.T) {
	var gotPath, gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Write([]byte("{\n  // comment\n  \"acls\": [],\n}\n"))
	}))
	defer ts.Close()

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"--tailnet=example.com",
		"--bearer-token=tok",
		"policy", "get",
	}, &out, &errOut, emptyEnv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/v2/tailnet/example.com/acl" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Bearer tok" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if out.String() != "{\n  // comment\n  \"acls\": [],\n}\n" {
		t.Fatalf("out = %q", out.String())
	}
}

func TestAPIKeyFromFile(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "api-key")
	if err := os.WriteFile(keyFile, []byte("tskey-api-test\n"), 0600); err != nil {
		t.Fatal(err)
	}

	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Write([]byte("{\"acls\":[]}"))
	}))
	defer ts.Close()

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"--tailnet=example.com",
		"--api-key=file:" + keyFile,
		"policy", "get",
	}, &out, &errOut, emptyEnv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Basic dHNrZXktYXBpLXRlc3Q6" {
		t.Fatalf("authorization = %q", gotAuth)
	}
}

func TestBearerTokenFromEnvFile(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("token-from-file\n"), 0600); err != nil {
		t.Fatal(err)
	}

	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Write([]byte("{\"acls\":[]}"))
	}))
	defer ts.Close()

	getenv := func(name string) (string, bool) {
		switch name {
		case "TAILSCALE_ACCESS_TOKEN":
			return "file:" + tokenFile, true
		default:
			return "", false
		}
	}

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"--tailnet=example.com",
		"policy", "get",
	}, &out, &errOut, getenv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer token-from-file" {
		t.Fatalf("authorization = %q", gotAuth)
	}
}

func TestConfigTailnetProfiles(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(t.TempDir(), "api-key")
	if err := os.WriteFile(keyFile, []byte("tskey-api-from-file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	getenv := func(name string) (string, bool) {
		if name == "TSADM_CONFIG_DIR" {
			return dir, true
		}
		return "", false
	}

	for _, cmd := range [][]string{
		{"config", "add-tailnet", "--check=false", "foo", "example.com", "file:" + keyFile},
		{"config", "set-default-tailnet", "foo"},
	} {
		var out, errOut bytes.Buffer
		if err := run(context.Background(), cmd, &out, &errOut, getenv, nil); err != nil {
			t.Fatalf("%v: %v", cmd, err)
		}
		if out.String() != "ok\n" {
			t.Fatalf("%v output = %q", cmd, out.String())
		}
	}

	target, err := os.Readlink(filepath.Join(dir, "default"))
	if err != nil {
		t.Fatal(err)
	}
	if target != "foo" {
		t.Fatalf("default symlink = %q", target)
	}

	var out, errOut bytes.Buffer
	if err := run(context.Background(), []string{"config", "list-tailnets"}, &out, &errOut, getenv, nil); err != nil {
		t.Fatal(err)
	}
	want := "ALIAS  DEFAULT  TAILNET      AUTH     CREDENTIAL\nfoo    yes      example.com  api-key  file:" + keyFile + "\n"
	if out.String() != want {
		t.Fatalf("list output = %q", out.String())
	}

	var gotPath, gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Write([]byte("{\"users\":[]}"))
	}))
	defer ts.Close()

	out.Reset()
	errOut.Reset()
	err = run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"user", "list",
	}, &out, &errOut, getenv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/v2/tailnet/example.com/users" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Basic dHNrZXktYXBpLWZyb20tZmlsZTo=" {
		t.Fatalf("authorization = %q", gotAuth)
	}
}

func TestTailnetAliasWithExplicitCredentialOverride(t *testing.T) {
	dir := t.TempDir()
	getenv := func(name string) (string, bool) {
		if name == "TSADM_CONFIG_DIR" {
			return dir, true
		}
		return "", false
	}

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"config", "add-tailnet", "--check=false", "foo", "example.com", "stored-profile-key",
	}, &out, &errOut, getenv, nil)
	if err != nil {
		t.Fatal(err)
	}

	var gotPath, gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Write([]byte("{\"users\":[]}"))
	}))
	defer ts.Close()

	out.Reset()
	errOut.Reset()
	err = run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"--tailnet=foo",
		"--api-key=explicit-key",
		"user", "list",
	}, &out, &errOut, getenv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/v2/tailnet/example.com/users" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Basic ZXhwbGljaXQta2V5Og==" {
		t.Fatalf("authorization = %q", gotAuth)
	}
}

func TestConfigListDoesNotResolveCredentials(t *testing.T) {
	dir := t.TempDir()
	getenv := func(name string) (string, bool) {
		if name == "TSADM_CONFIG_DIR" {
			return dir, true
		}
		return "", false
	}

	for _, cmd := range [][]string{
		{"config", "add-tailnet", "--check=false", "foo", "example.com", "file:/missing/key"},
		{"config", "set-default-tailnet", "foo"},
		{"config", "list-tailnets"},
	} {
		var out, errOut bytes.Buffer
		if err := run(context.Background(), cmd, &out, &errOut, getenv, nil); err != nil {
			t.Fatalf("%v: %v", cmd, err)
		}
	}
}

func TestConfigAddTailnetPrompts(t *testing.T) {
	dir := t.TempDir()
	getenv := func(name string) (string, bool) {
		if name == "TSADM_CONFIG_DIR" {
			return dir, true
		}
		return "", false
	}

	var out, errOut bytes.Buffer
	err := runWithInput(context.Background(),
		[]string{"config", "add-tailnet", "--check=false"},
		strings.NewReader("foo\nexample.com\nfile:/tmp/foo.key\n"),
		&out,
		&errOut,
		getenv,
		nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != "ok\n" {
		t.Fatalf("output = %q", out.String())
	}
	wantPrompts := "Alias: Tailnet: Credential: \nTo make this tailnet the default, run:\n  tsadm config set-default-tailnet foo\n"
	if errOut.String() != wantPrompts {
		t.Fatalf("prompts = %q", errOut.String())
	}
	body, err := os.ReadFile(filepath.Join(dir, "foo"))
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"tailnet\": \"example.com\",\n  \"apiKey\": \"file:/tmp/foo.key\"\n}\n"
	if string(body) != want {
		t.Fatalf("profile = %q", string(body))
	}
}

func TestConfigAddTailnetPromptsMissingSuffix(t *testing.T) {
	dir := t.TempDir()
	getenv := func(name string) (string, bool) {
		if name == "TSADM_CONFIG_DIR" {
			return dir, true
		}
		return "", false
	}

	var out, errOut bytes.Buffer
	err := runWithInput(context.Background(),
		[]string{"config", "add-tailnet", "--bearer-token", "--check=false", "foo"},
		strings.NewReader("example.com\nfile:/tmp/token\n"),
		&out,
		&errOut,
		getenv,
		nil)
	if err != nil {
		t.Fatal(err)
	}
	wantPrompts := "Tailnet: Credential: \nTo make this tailnet the default, run:\n  tsadm config set-default-tailnet foo\n"
	if errOut.String() != wantPrompts {
		t.Fatalf("prompts = %q", errOut.String())
	}
	body, err := os.ReadFile(filepath.Join(dir, "foo"))
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"tailnet\": \"example.com\",\n  \"bearerToken\": \"file:/tmp/token\"\n}\n"
	if string(body) != want {
		t.Fatalf("profile = %q", string(body))
	}
}

func TestConfigAddTailnetTooManyArgs(t *testing.T) {
	var out, errOut bytes.Buffer
	err := runWithInput(context.Background(),
		[]string{"config", "add-tailnet", "a", "b", "c", "d"},
		strings.NewReader(""),
		&out,
		&errOut,
		emptyEnv,
		nil)
	if err == nil {
		t.Fatalf("expected error, got output %q", out.String())
	}
}

func TestConfigAddTailnetChecksCredentials(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(t.TempDir(), "api-key")
	if err := os.WriteFile(keyFile, []byte("tskey-api-check\n"), 0600); err != nil {
		t.Fatal(err)
	}
	getenv := func(name string) (string, bool) {
		if name == "TSADM_CONFIG_DIR" {
			return dir, true
		}
		return "", false
	}

	var gotPath, gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Write([]byte(`{"devices":[]}`))
	}))
	defer ts.Close()

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"config", "add-tailnet", "foo", "example.com", "file:" + keyFile,
	}, &out, &errOut, getenv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/v2/tailnet/example.com/devices" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Basic dHNrZXktYXBpLWNoZWNrOg==" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if out.String() != "ok\n" {
		t.Fatalf("output = %q", out.String())
	}
	if !strings.Contains(errOut.String(), "tsadm config set-default-tailnet foo") {
		t.Fatalf("stderr = %q", errOut.String())
	}

	gotPath = ""
	gotAuth = ""
	out.Reset()
	errOut.Reset()
	err = run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"config", "check", "foo",
	}, &out, &errOut, getenv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/v2/tailnet/example.com/devices" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Basic dHNrZXktYXBpLWNoZWNrOg==" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if out.String() != "ok\n" {
		t.Fatalf("check output = %q", out.String())
	}
}

func TestConfigAddTailnetInfersBearerToken(t *testing.T) {
	dir := t.TempDir()
	getenv := func(name string) (string, bool) {
		if name == "TSADM_CONFIG_DIR" {
			return dir, true
		}
		return "", false
	}

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"config", "add-tailnet", "--check=false", "foo", "example.com", "tskey-client-client123-test",
	}, &out, &errOut, getenv, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "foo"))
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"tailnet\": \"example.com\",\n  \"oauthClientID\": \"client123\",\n  \"oauthSecret\": \"tskey-client-client123-test\"\n}\n"
	if string(body) != want {
		t.Fatalf("profile = %q", string(body))
	}
}

func TestTailnetProfileClientTokenAPIKeyUsesOAuth(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "foo"), []byte(`{"tailnet":"example.com","apiKey":"tskey-client-client123-secret"}`), 0600); err != nil {
		t.Fatal(err)
	}
	getenv := func(name string) (string, bool) {
		if name == "TSADM_CONFIG_DIR" {
			return dir, true
		}
		return "", false
	}

	var gotPath, gotAuth, gotTokenForm string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/oauth/token":
			if r.Method != "POST" {
				t.Errorf("method = %q", r.Method)
			}
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			gotTokenForm = r.Form.Encode()
			w.Write([]byte(`{"access_token":"access-token","token_type":"Bearer"}`))
		case "/api/v2/tailnet/example.com/users":
			gotPath = r.URL.Path
			gotAuth = r.Header.Get("Authorization")
			w.Write([]byte("{\"users\":[]}"))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"--tailnet=foo",
		"user", "list",
	}, &out, &errOut, getenv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/v2/tailnet/example.com/users" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Bearer access-token" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if gotTokenForm != "client_id=client123&client_secret=tskey-client-client123-secret&grant_type=client_credentials" {
		t.Fatalf("token form = %q", gotTokenForm)
	}
}

func TestAPIKeyClientTokenFromFileUsesOAuth(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(keyFile, []byte("tskey-client-client123-file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/oauth/token":
			w.Write([]byte(`{"access_token":"file-access-token","token_type":"Bearer"}`))
		case "/api/v2/tailnet/example.com/acl":
			gotAuth = r.Header.Get("Authorization")
			w.Write([]byte("{\"acls\":[]}"))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"--tailnet=example.com",
		"--api-key=file:" + keyFile,
		"policy", "get",
	}, &out, &errOut, emptyEnv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer file-access-token" {
		t.Fatalf("authorization = %q", gotAuth)
	}
}

func TestConfigCheckDefaultTailnetOAuth(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "foo"), []byte(`{"tailnet":"example.com","oauthSecret":"tskey-client-client123-secret"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("foo", filepath.Join(dir, "default")); err != nil {
		t.Fatal(err)
	}
	getenv := func(name string) (string, bool) {
		if name == "TSADM_CONFIG_DIR" {
			return dir, true
		}
		return "", false
	}

	var gotTokenForm, gotKeyAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/oauth/token":
			if r.Method != "POST" {
				t.Errorf("method = %q", r.Method)
			}
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			gotTokenForm = r.Form.Encode()
			w.Write([]byte(`{"access_token":"access-token","token_type":"Bearer"}`))
		case "/api/v2/tailnet/example.com/keys/client123":
			gotKeyAuth = r.Header.Get("Authorization")
			w.Write([]byte(`{"id":"client123"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"config", "check",
	}, &out, &errOut, getenv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotTokenForm != "client_id=client123&client_secret=tskey-client-client123-secret&grant_type=client_credentials" {
		t.Fatalf("token form = %q", gotTokenForm)
	}
	if gotKeyAuth != "Bearer access-token" {
		t.Fatalf("key authorization = %q", gotKeyAuth)
	}
	if out.String() != "ok\n" {
		t.Fatalf("output = %q", out.String())
	}
}

func TestMissingCredentialsMentionsSingleTailnetAlias(t *testing.T) {
	dir := t.TempDir()
	getenv := func(name string) (string, bool) {
		if name == "TSADM_CONFIG_DIR" {
			return dir, true
		}
		return "", false
	}

	var out, errOut bytes.Buffer
	if err := run(context.Background(), []string{
		"config", "add-tailnet", "--check=false", "foo", "example.com", "stored-profile-key",
	}, &out, &errOut, getenv, nil); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	err := run(context.Background(), []string{"user", "list"}, &out, &errOut, getenv, nil)
	if err == nil {
		t.Fatalf("expected error, got output %q", out.String())
	}
	got := err.Error()
	for _, want := range []string{
		"missing credentials",
		"configured tailnet alias is foo",
		"use --tailnet=foo",
		"tsadm config set-default-tailnet foo",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("error %q does not contain %q", got, want)
		}
	}
}

func TestMissingCredentialsMentionsMultipleTailnetAliases(t *testing.T) {
	dir := t.TempDir()
	getenv := func(name string) (string, bool) {
		if name == "TSADM_CONFIG_DIR" {
			return dir, true
		}
		return "", false
	}

	for _, cmd := range [][]string{
		{"config", "add-tailnet", "--check=false", "foo", "example.com", "stored-profile-key"},
		{"config", "add-tailnet", "--check=false", "bar", "example.net", "stored-profile-key"},
	} {
		var out, errOut bytes.Buffer
		if err := run(context.Background(), cmd, &out, &errOut, getenv, nil); err != nil {
			t.Fatalf("%v: %v", cmd, err)
		}
	}

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{"user", "list"}, &out, &errOut, getenv, nil)
	if err == nil {
		t.Fatalf("expected error, got output %q", out.String())
	}
	got := err.Error()
	for _, want := range []string{
		"configured tailnet aliases are bar, foo",
		"use --tailnet={bar|foo}",
		"tsadm config set-default-tailnet <alias>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("error %q does not contain %q", got, want)
		}
	}
}

func TestPolicyGetJSON(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("{\n  // comment\n  \"acls\": [],\n}\n"))
	}))
	defer ts.Close()

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"--tailnet=example.com",
		"--api-key=tskey-api-test",
		"policy", "get", "--json",
	}, &out, &errOut, emptyEnv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != "{\n  \"acls\": []\n}\n" {
		t.Fatalf("out = %q", out.String())
	}
}

func TestDeviceGet(t *testing.T) {
	var gotPath string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Write([]byte(`{"id":"n123"}` + "\n"))
	}))
	defer ts.Close()

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"--api-key=tskey-api-test",
		"device", "get", "--json", "n123",
	}, &out, &errOut, emptyEnv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/v2/device/n123" {
		t.Fatalf("path = %q", gotPath)
	}
	want := `{
  "addresses": null,
  "name": "",
  "id": "n123",
  "nodeId": "",
  "authorized": false,
  "user": "",
  "tags": null,
  "keyExpiryDisabled": false,
  "blocksIncomingConnections": false,
  "clientVersion": "",
  "created": "0001-01-01T00:00:00Z",
  "expires": "0001-01-01T00:00:00Z",
  "hostname": "",
  "isEphemeral": false,
  "isExternal": false,
  "connectedToControl": false,
  "lastSeen": null,
  "machineKey": "",
  "nodeKey": "",
  "os": "",
  "tailnetLockError": "",
  "tailnetLockKey": "",
  "updateAvailable": false,
  "postureIdentity": null,
  "sshEnabled": false,
  "AdvertisedRoutes": null,
  "enabledRoutes": null,
  "clientConnectivity": null,
  "distro": null
}
`
	if out.String() != want {
		t.Fatalf("out = %q", out.String())
	}
}

func TestJSONFlagPlacement(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":"n123"}` + "\n"))
	}))
	defer ts.Close()

	for _, tt := range []struct {
		name string
		args []string
	}{
		{
			name: "json is not global",
			args: []string{
				"--base-url=" + ts.URL,
				"--api-key=tskey-api-test",
				"--json",
				"device", "get", "n123",
			},
		},
		{
			name: "json is not trailing",
			args: []string{
				"--base-url=" + ts.URL,
				"--api-key=tskey-api-test",
				"device", "get", "n123", "--json",
			},
		},
		{
			name: "global flag is not leaf flag",
			args: []string{
				"--base-url=" + ts.URL,
				"--api-key=tskey-api-test",
				"device", "list", "--tailnet=example.com",
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			err := run(context.Background(), tt.args, &out, &errOut, emptyEnv, ts.Client())
			if err == nil {
				t.Fatalf("expected error, got output %q", out.String())
			}
		})
	}
}

func TestDevicesListTable(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"devices":[{"addresses":["100.64.0.1"],"name":"host.example.ts.net","nodeId":"n1","user":"alice@example.com","os":"linux","connectedToControl":true}]}`))
	}))
	defer ts.Close()

	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{
		"--base-url=" + ts.URL,
		"--tailnet=example.com",
		"--api-key=tskey-api-test",
		"devices", "list",
	}, &out, &errOut, emptyEnv, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	want := "ADDR        NAME                 USER               OS     STATUS  NODE ID\n100.64.0.1  host.example.ts.net  alice@example.com  linux  online  n1\n"
	if out.String() != want {
		t.Fatalf("out = %q", out.String())
	}
}

func TestPolicySetAndValidate(t *testing.T) {
	policyFile := filepath.Join(t.TempDir(), "policy.hujson")
	policyBody := "{\n  \"grants\": [],\n}\n"
	if err := os.WriteFile(policyFile, []byte(policyBody), 0600); err != nil {
		t.Fatal(err)
	}

	var paths []string
	var bodies []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		paths = append(paths, r.Method+" "+r.URL.Path)
		bodies = append(bodies, string(body))
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	for _, cmd := range [][]string{
		{"policy", "validate", "--from-file=" + policyFile},
		{"policy", "set", "--from-file=" + policyFile},
	} {
		var out, errOut bytes.Buffer
		args := append([]string{"--base-url=" + ts.URL, "--tailnet=example.com", "--api-key=tskey-api-test"}, cmd...)
		if err := run(context.Background(), args, &out, &errOut, emptyEnv, ts.Client()); err != nil {
			t.Fatal(err)
		}
		if out.String() != "ok\n" {
			t.Fatalf("out = %q", out.String())
		}
	}
	wantPaths := []string{
		"POST /api/v2/tailnet/example.com/acl/validate",
		"POST /api/v2/tailnet/example.com/acl",
	}
	if !equalStrings(paths, wantPaths) {
		t.Fatalf("paths = %#v", paths)
	}
	for _, body := range bodies {
		if body != policyBody {
			t.Fatalf("body = %q", body)
		}
	}
}

func TestDevicesListAndMutations(t *testing.T) {
	dir := t.TempDir()
	routesFile := writeTempFile(t, dir, "routes.json", `{"routes":["10.0.1.0/24"]}`)
	attrsFile := writeTempFile(t, dir, "attrs.json", `{"custom:serial":"abc123","custom:asset":{"value":42,"comment":"inventory"}}`)

	var paths []string
	var bodies []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		paths = append(paths, r.Method+" "+r.URL.Path)
		bodies = append(bodies, string(body))
		switch r.URL.Path {
		case "/api/v2/tailnet/example.com/devices":
			w.Write([]byte(`{"devices":[{"id":"n1"}]}`))
		case "/api/v2/device/n1/routes":
			if r.Method == http.MethodGet {
				w.Write([]byte(`{"advertisedRoutes":["10.0.0.0/24"],"enabledRoutes":[]}`))
			}
		case "/api/v2/device/n1/attributes":
			w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer ts.Close()

	cmds := [][]string{
		{"devices", "list"},
		{"device", "authorize", "n1"},
		{"device", "deauthorize", "n1"},
		{"device", "rename", "n1", "new-name"},
		{"device", "reset-name", "n1"},
		{"device", "expire-key", "n1"},
		{"device", "ip", "set", "n1", "100.64.0.9"},
		{"device", "tags", "set", "n1", "tag:prod"},
		{"device", "routes", "list", "n1"},
		{"device", "routes", "set", "n1", "10.0.0.0/24"},
		{"device", "routes", "set", "--from-file=" + routesFile, "n1"},
		{"device", "attrs", "get", "n1"},
		{"device", "attrs", "set", "--comment=inventory", "n1", "custom:asset-tag", "42"},
		{"device", "attrs", "delete", "n1", "custom:asset-tag"},
		{"device", "attrs", "patch", "--from-file=" + attrsFile, "n1"},
		{"device", "delete", "n1"},
	}
	for _, cmd := range cmds {
		var out, errOut bytes.Buffer
		args := append([]string{"--base-url=" + ts.URL, "--tailnet=example.com", "--api-key=tskey-api-test"}, cmd...)
		if err := run(context.Background(), args, &out, &errOut, emptyEnv, ts.Client()); err != nil {
			t.Fatalf("%v: %v", cmd, err)
		}
	}

	wantPaths := []string{
		"GET /api/v2/tailnet/example.com/devices",
		"POST /api/v2/device/n1/authorized",
		"POST /api/v2/device/n1/authorized",
		"POST /api/v2/device/n1/name",
		"POST /api/v2/device/n1/name",
		"POST /api/v2/device/n1/expire-key",
		"POST /api/v2/device/n1/ip",
		"POST /api/v2/device/n1/tags",
		"GET /api/v2/device/n1/routes",
		"POST /api/v2/device/n1/routes",
		"POST /api/v2/device/n1/routes",
		"GET /api/v2/device/n1/attributes",
		"POST /api/v2/device/n1/attributes/custom:asset-tag",
		"DELETE /api/v2/device/n1/attributes/custom:asset-tag",
		"POST /api/v2/device/n1/attributes/custom:asset",
		"POST /api/v2/device/n1/attributes/custom:serial",
		"DELETE /api/v2/device/n1",
	}
	if !equalStrings(paths, wantPaths) {
		t.Fatalf("paths = %#v", paths)
	}
	wantBodies := []string{
		"",
		`{"authorized":true}`,
		`{"authorized":false}`,
		`{"name":"new-name"}`,
		`{"name":""}`,
		"",
		`{"ipv4":"100.64.0.9"}`,
		`{"tags":["tag:prod"]}`,
		"",
		`{"routes":["10.0.0.0/24"]}`,
		`{"routes":["10.0.1.0/24"]}`,
		"",
		`{"comment":"inventory","value":42}`,
		"",
		`{"comment":"inventory","value":42}`,
		`{"value":"abc123"}`,
		"",
	}
	if !equalStrings(bodies, wantBodies) {
		t.Fatalf("bodies = %#v", bodies)
	}
}

func TestBreadthReadCommands(t *testing.T) {
	var paths []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/api/v2/tailnet/example.com/keys":
			w.Write([]byte(`{"keys":[{"id":"k1"}]}`))
		case "/api/v2/tailnet/example.com/dns/nameservers":
			w.Write([]byte(`{"dns":["1.1.1.1"]}`))
		case "/api/v2/tailnet/example.com/users":
			w.Write([]byte(`{"users":[]}`))
		case "/api/v2/tailnet/example.com/settings":
			w.Write([]byte(`{}`))
		case "/api/v2/tailnet/example.com/contacts":
			w.Write([]byte(`{}`))
		case "/api/v2/tailnet/example.com/webhooks":
			w.Write([]byte(`{"webhooks":[]}`))
		case "/api/v2/tailnet/example.com/vip-services":
			w.Write([]byte(`{"vipServices":[]}`))
		case "/api/v2/tailnet/example.com/posture/integrations":
			w.Write([]byte(`{"integrations":[]}`))
		case "/api/v2/tailnet/example.com/logging/configuration/stream":
			w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	cmds := [][]string{
		{"key", "list"},
		{"dns", "nameservers", "list"},
		{"user", "list"},
		{"settings", "get"},
		{"contact", "get"},
		{"webhook", "list"},
		{"service", "list"},
		{"posture", "integrations", "list"},
		{"logs", "stream", "get", "configuration"},
	}
	for _, cmd := range cmds {
		var out, errOut bytes.Buffer
		args := append([]string{"--base-url=" + ts.URL, "--tailnet=example.com", "--api-key=tskey-api-test"}, cmd...)
		if err := run(context.Background(), args, &out, &errOut, emptyEnv, ts.Client()); err != nil {
			t.Fatalf("%v: %v", cmd, err)
		}
	}
	if len(paths) != len(cmds) {
		t.Fatalf("got %d paths, want %d: %#v", len(paths), len(cmds), paths)
	}
}

func TestPluralListAliases(t *testing.T) {
	var paths []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/api/v2/tailnet/example.com/devices":
			w.Write([]byte(`{"devices":[]}`))
		case "/api/v2/tailnet/example.com/keys":
			w.Write([]byte(`{"keys":[]}`))
		case "/api/v2/tailnet/example.com/users":
			w.Write([]byte(`{"users":[]}`))
		case "/api/v2/tailnet/example.com/contacts":
			w.Write([]byte(`{}`))
		case "/api/v2/tailnet/example.com/webhooks":
			w.Write([]byte(`{"webhooks":[]}`))
		case "/api/v2/tailnet/example.com/vip-services":
			w.Write([]byte(`{"vipServices":[]}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	for _, cmd := range [][]string{
		{"devices", "list"},
		{"keys", "list"},
		{"users", "list"},
		{"contacts", "get"},
		{"webhooks", "list"},
		{"services", "list"},
	} {
		runTestCommand(t, ts, cmd...)
	}
	if len(paths) != 6 {
		t.Fatalf("paths = %#v", paths)
	}
}

func TestKeyCommands(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "key.json")
	keyBody := `{"description":"test","expirySeconds":3600}`
	if err := os.WriteFile(keyFile, []byte(keyBody), 0600); err != nil {
		t.Fatal(err)
	}

	var got []requestRecord
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, readRequestRecord(t, r))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/tailnet/example.com/keys":
			w.Write([]byte(`{"keys":[{"id":"k1"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/tailnet/example.com/keys/k1":
			w.Write([]byte(`{"id":"k1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/tailnet/example.com/keys":
			w.Write([]byte(`{"id":"k2"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v2/tailnet/example.com/keys/k1":
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	cmds := [][]string{
		{"keys", "list"},
		{"keys", "list", "--user-only"},
		{"key", "get", "k1"},
		{"key", "create", "--from-file=" + keyFile},
		{"key", "delete", "k1"},
	}
	for _, cmd := range cmds {
		runTestCommand(t, ts, cmd...)
	}

	want := []requestRecord{
		{method: "GET", path: "/api/v2/tailnet/example.com/keys", query: "all=true"},
		{method: "GET", path: "/api/v2/tailnet/example.com/keys"},
		{method: "GET", path: "/api/v2/tailnet/example.com/keys/k1"},
		{method: "POST", path: "/api/v2/tailnet/example.com/keys", body: `{"capabilities":{"devices":{"create":{"reusable":false,"ephemeral":false,"tags":null,"preauthorized":false}}},"expirySeconds":3600,"description":"test"}`},
		{method: "DELETE", path: "/api/v2/tailnet/example.com/keys/k1"},
	}
	if !equalRecords(got, want) {
		t.Fatalf("requests = %#v", got)
	}
}

func TestDNSCommands(t *testing.T) {
	dir := t.TempDir()
	nameserversFile := writeTempFile(t, dir, "nameservers.json", `{"dns":["9.9.9.9"]}`)
	prefsFile := writeTempFile(t, dir, "prefs.json", `{"magicDNS":true}`)
	searchpathsFile := writeTempFile(t, dir, "searchpaths.json", `{"searchPaths":["svc.example.com"]}`)
	splitFile := writeTempFile(t, dir, "split.json", `{"corp.example.com":["10.0.0.53"]}`)
	configFile := writeTempFile(t, dir, "config.json", `{"nameservers":[{"address":"1.1.1.1"}],"preferences":{"magicDNS":true}}`)

	var got []requestRecord
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, readRequestRecord(t, r))
		switch r.URL.Path {
		case "/api/v2/tailnet/example.com/dns/nameservers":
			if r.Method == http.MethodGet {
				w.Write([]byte(`{"dns":["1.1.1.1"]}`))
			}
		case "/api/v2/tailnet/example.com/dns/preferences":
			if r.Method == http.MethodGet {
				w.Write([]byte(`{"magicDNS":true}`))
			}
		case "/api/v2/tailnet/example.com/dns/searchpaths":
			if r.Method == http.MethodGet {
				w.Write([]byte(`{"searchPaths":["corp.example.com"]}`))
			}
		case "/api/v2/tailnet/example.com/dns/split-dns":
			if r.Method == http.MethodGet || r.Method == http.MethodPatch {
				w.Write([]byte(`{"corp.example.com":["10.0.0.53"]}`))
			}
		case "/api/v2/tailnet/example.com/dns/configuration":
			if r.Method == http.MethodGet {
				w.Write([]byte(`{"nameservers":[{"address":"1.1.1.1"}]}`))
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	cmds := [][]string{
		{"dns", "nameservers", "list"},
		{"dns", "nameservers", "set", "1.1.1.1", "8.8.8.8"},
		{"dns", "nameservers", "set", "--from-file=" + nameserversFile},
		{"dns", "preferences", "get"},
		{"dns", "preferences", "set", "--magic-dns=false"},
		{"dns", "preferences", "set", "--from-file=" + prefsFile},
		{"dns", "searchpaths", "list"},
		{"dns", "searchpaths", "set", "corp.example.com"},
		{"dns", "searchpaths", "set", "--from-file=" + searchpathsFile},
		{"dns", "split", "get"},
		{"dns", "split", "set", "--from-file=" + splitFile},
		{"dns", "split", "update", "--from-file=" + splitFile},
		{"dns", "split", "patch", "--domain=dev.example.com", "--nameserver=10.0.0.54", "--nameserver=10.0.0.55"},
		{"dns", "split", "delete-domain", "dev.example.com"},
		{"dns", "config", "get"},
		{"dns", "config", "set", "--from-file=" + configFile},
	}
	for _, cmd := range cmds {
		runTestCommand(t, ts, cmd...)
	}

	want := []requestRecord{
		{method: "GET", path: "/api/v2/tailnet/example.com/dns/nameservers"},
		{method: "POST", path: "/api/v2/tailnet/example.com/dns/nameservers", body: `{"dns":["1.1.1.1","8.8.8.8"]}`},
		{method: "POST", path: "/api/v2/tailnet/example.com/dns/nameservers", body: `{"dns":["9.9.9.9"]}`},
		{method: "GET", path: "/api/v2/tailnet/example.com/dns/preferences"},
		{method: "POST", path: "/api/v2/tailnet/example.com/dns/preferences", body: `{"magicDNS":false}`},
		{method: "POST", path: "/api/v2/tailnet/example.com/dns/preferences", body: `{"magicDNS":true}`},
		{method: "GET", path: "/api/v2/tailnet/example.com/dns/searchpaths"},
		{method: "POST", path: "/api/v2/tailnet/example.com/dns/searchpaths", body: `{"searchPaths":["corp.example.com"]}`},
		{method: "POST", path: "/api/v2/tailnet/example.com/dns/searchpaths", body: `{"searchPaths":["svc.example.com"]}`},
		{method: "GET", path: "/api/v2/tailnet/example.com/dns/split-dns"},
		{method: "PUT", path: "/api/v2/tailnet/example.com/dns/split-dns", body: `{"corp.example.com":["10.0.0.53"]}`},
		{method: "PATCH", path: "/api/v2/tailnet/example.com/dns/split-dns", body: `{"corp.example.com":["10.0.0.53"]}`},
		{method: "PATCH", path: "/api/v2/tailnet/example.com/dns/split-dns", body: `{"dev.example.com":["10.0.0.54","10.0.0.55"]}`},
		{method: "PATCH", path: "/api/v2/tailnet/example.com/dns/split-dns", body: `{"dev.example.com":null}`},
		{method: "GET", path: "/api/v2/tailnet/example.com/dns/configuration"},
		{method: "POST", path: "/api/v2/tailnet/example.com/dns/configuration", body: `{"nameservers":[{"address":"1.1.1.1"}],"preferences":{"magicDNS":true}}`},
	}
	if !equalRecords(got, want) {
		t.Fatalf("requests = %#v", got)
	}
}

func TestSettingsPatch(t *testing.T) {
	settingsFile := writeTempFile(t, t.TempDir(), "settings.json", `{"devicesApprovalOn":true}`)
	var got []requestRecord
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, readRequestRecord(t, r))
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	runTestCommand(t, ts, "settings", "patch", "--from-file="+settingsFile)

	want := []requestRecord{
		{method: "PATCH", path: "/api/v2/tailnet/example.com/settings", body: `{"aclsExternallyManagedOn":null,"aclsExternalLink":null,"devicesApprovalOn":true}`},
	}
	if !equalRecords(got, want) {
		t.Fatalf("requests = %#v", got)
	}
}

func TestSettingPatchFlags(t *testing.T) {
	var got []requestRecord
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, readRequestRecord(t, r))
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	runTestCommand(t, ts, "setting", "patch",
		"--devices-approval-on=true",
		"--users-approval-on=false",
		"--external-tailnets-allowed-for=admin",
		"--devices-key-duration-days=90",
	)

	want := []requestRecord{
		{method: "PATCH", path: "/api/v2/tailnet/example.com/settings", body: `{"aclsExternallyManagedOn":null,"aclsExternalLink":null,"devicesApprovalOn":true,"devicesKeyDurationDays":90,"usersApprovalOn":false,"usersRoleAllowedToJoinExternalTailnets":"admin"}`},
	}
	if !equalRecords(got, want) {
		t.Fatalf("requests = %#v", got)
	}
}

func TestContactCommands(t *testing.T) {
	var got []requestRecord
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, readRequestRecord(t, r))
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	cmds := [][]string{
		{"contact", "set", "account", "account@example.com"},
		{"contact", "set", "support", "support@example.com"},
		{"contact", "resend-verification", "security"},
	}
	for _, cmd := range cmds {
		runTestCommand(t, ts, cmd...)
	}

	want := []requestRecord{
		{method: "PATCH", path: "/api/v2/tailnet/example.com/contacts/account", body: `{"email":"account@example.com"}`},
		{method: "PATCH", path: "/api/v2/tailnet/example.com/contacts/support", body: `{"email":"support@example.com"}`},
		{method: "POST", path: "/api/v2/tailnet/example.com/contacts/security/resend-verification-email"},
	}
	if !equalRecords(got, want) {
		t.Fatalf("requests = %#v", got)
	}
}

func TestWebhookMutationCommands(t *testing.T) {
	createFile := writeTempFile(t, t.TempDir(), "webhook.json", `{"endpointUrl":"https://example.com/file","providerType":"slack","subscriptions":["userCreated"]}`)
	patchFile := writeTempFile(t, t.TempDir(), "patch.json", `{"subscriptions":["nodeApproved"]}`)
	var got []requestRecord
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, readRequestRecord(t, r))
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/tailnet/example.com/webhooks":
			w.Write([]byte(`{"endpointId":"wh-new"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v2/webhooks/wh1":
			w.Write([]byte(`{"endpointId":"wh1"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v2/webhooks/wh1":
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	cmds := [][]string{
		{"webhook", "create", "--url=https://example.com/hook", "--provider=slack", "--subscription=nodeCreated", "--subscription=userCreated"},
		{"webhook", "create", "--from-file=" + createFile},
		{"webhook", "patch", "--subscription=nodeApproved", "wh1"},
		{"webhook", "patch", "--from-file=" + patchFile, "wh1"},
		{"webhook", "delete", "wh1"},
	}
	for _, cmd := range cmds {
		runTestCommand(t, ts, cmd...)
	}

	want := []requestRecord{
		{method: "POST", path: "/api/v2/tailnet/example.com/webhooks", body: `{"endpointUrl":"https://example.com/hook","providerType":"slack","subscriptions":["nodeCreated","userCreated"]}`},
		{method: "POST", path: "/api/v2/tailnet/example.com/webhooks", body: `{"endpointUrl":"https://example.com/file","providerType":"slack","subscriptions":["userCreated"]}`},
		{method: "PATCH", path: "/api/v2/webhooks/wh1", body: `{"subscriptions":["nodeApproved"]}`},
		{method: "PATCH", path: "/api/v2/webhooks/wh1", body: `{"subscriptions":["nodeApproved"]}`},
		{method: "DELETE", path: "/api/v2/webhooks/wh1"},
	}
	if !equalRecords(got, want) {
		t.Fatalf("requests = %#v", got)
	}
}

func TestServiceMutationCommands(t *testing.T) {
	serviceFile := writeTempFile(t, t.TempDir(), "service.json", `{"addrs":["100.64.0.10"],"ports":["tcp:443"],"tags":["tag:prod"],"comment":"prod"}`)
	var got []requestRecord
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, readRequestRecord(t, r))
		switch r.URL.Path {
		case "/api/v2/tailnet/example.com/vip-services/svc:prod/devices":
			w.Write([]byte(`{"devices":[{"nodeId":"n1","name":"host","user":"alice@example.com","addresses":["100.64.0.1"],"approved":true,"online":true}]}`))
		case "/api/v2/tailnet/example.com/vip-services/svc:prod/devices/n1/approval":
			if r.Method == http.MethodGet {
				w.Write([]byte(`{"approved":true}`))
				return
			}
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer ts.Close()

	cmds := [][]string{
		{"service", "set", "--from-file=" + serviceFile, "svc:prod"},
		{"service", "devices", "list", "svc:prod"},
		{"service", "device", "approval", "get", "svc:prod", "n1"},
		{"service", "device", "approval", "set", "--approved=true", "svc:prod", "n1"},
		{"service", "delete", "svc:prod"},
	}
	for _, cmd := range cmds {
		runTestCommand(t, ts, cmd...)
	}

	want := []requestRecord{
		{method: "PUT", path: "/api/v2/tailnet/example.com/vip-services/svc:prod", body: `{"name":"svc:prod","addrs":["100.64.0.10"],"comment":"prod","ports":["tcp:443"],"tags":["tag:prod"]}`},
		{method: "GET", path: "/api/v2/tailnet/example.com/vip-services/svc:prod/devices"},
		{method: "GET", path: "/api/v2/tailnet/example.com/vip-services/svc:prod/devices/n1/approval"},
		{method: "PATCH", path: "/api/v2/tailnet/example.com/vip-services/svc:prod/devices/n1/approval", body: `{"approved":true}`},
		{method: "DELETE", path: "/api/v2/tailnet/example.com/vip-services/svc:prod"},
	}
	if !equalRecords(got, want) {
		t.Fatalf("requests = %#v", got)
	}
}

func TestSingularReadAndActionCommands(t *testing.T) {
	var got []requestRecord
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, readRequestRecord(t, r))
		switch r.URL.Path {
		case "/api/v2/users/u1":
			w.Write([]byte(`{"id":"u1"}`))
		case "/api/v2/webhooks/wh1":
			w.Write([]byte(`{"endpointId":"wh1"}`))
		case "/api/v2/webhooks/wh1/test":
			w.WriteHeader(http.StatusOK)
		case "/api/v2/webhooks/wh1/rotate":
			w.Write([]byte(`{"endpointId":"wh1","secret":"new"}`))
		case "/api/v2/tailnet/example.com/vip-services/svc:one":
			w.Write([]byte(`{"name":"svc:one"}`))
		case "/api/v2/posture/integrations/p1":
			w.Write([]byte(`{"id":"p1"}`))
		case "/api/v2/tailnet/example.com/aws-external-id":
			w.Write([]byte(`{"externalId":"eid","tailscaleAwsAccountId":"123"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	cmds := [][]string{
		{"user", "get", "u1"},
		{"webhook", "get", "wh1"},
		{"webhook", "test", "wh1"},
		{"webhook", "rotate-secret", "wh1"},
		{"service", "get", "svc:one"},
		{"posture", "integrations", "get", "p1"},
		{"logs", "aws-external-id", "get-or-create", "--reusable"},
	}
	for _, cmd := range cmds {
		runTestCommand(t, ts, cmd...)
	}

	want := []requestRecord{
		{method: "GET", path: "/api/v2/users/u1"},
		{method: "GET", path: "/api/v2/webhooks/wh1"},
		{method: "POST", path: "/api/v2/webhooks/wh1/test"},
		{method: "POST", path: "/api/v2/webhooks/wh1/rotate"},
		{method: "GET", path: "/api/v2/tailnet/example.com/vip-services/svc:one"},
		{method: "GET", path: "/api/v2/posture/integrations/p1"},
		{method: "POST", path: "/api/v2/tailnet/example.com/aws-external-id", body: `{"reusable":true}`},
	}
	if !equalRecords(got, want) {
		t.Fatalf("requests = %#v", got)
	}
}

func TestUserLifecycleCommands(t *testing.T) {
	var got []requestRecord
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, readRequestRecord(t, r))
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	cmds := [][]string{
		{"user", "role", "set", "u1", "admin"},
		{"user", "approve", "u1"},
		{"user", "suspend", "u1"},
		{"user", "restore", "u1"},
		{"user", "delete", "u1"},
	}
	for _, cmd := range cmds {
		out := runTestCommand(t, ts, cmd...)
		if out != "ok\n" {
			t.Fatalf("%v output = %q", cmd, out)
		}
	}

	want := []requestRecord{
		{method: "POST", path: "/api/v2/users/u1/role", body: `{"role":"admin"}`},
		{method: "POST", path: "/api/v2/users/u1/approve"},
		{method: "POST", path: "/api/v2/users/u1/suspend"},
		{method: "POST", path: "/api/v2/users/u1/restore"},
		{method: "POST", path: "/api/v2/users/u1/delete"},
	}
	if !equalRecords(got, want) {
		t.Fatalf("requests = %#v", got)
	}
}

func TestUserInviteCommands(t *testing.T) {
	inviteFile := writeTempFile(t, t.TempDir(), "invite.json", `[{"email":"bob@example.com","role":"member"}]`)
	var got []requestRecord
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, readRequestRecord(t, r))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/tailnet/example.com/user-invites":
			w.Write([]byte(`[{"id":"inv1","email":"alice@example.com","role":"member","inviteUrl":"https://login.tailscale.com/a/inv1"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/tailnet/example.com/user-invites":
			w.Write([]byte(`[{"id":"inv2","email":"bob@example.com","role":"member"}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/user-invites/inv1":
			w.Write([]byte(`{"id":"inv1","email":"alice@example.com","role":"member"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/user-invites/inv1/resend":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v2/user-invites/inv1":
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	cmds := [][]string{
		{"user-invites", "list"},
		{"user-invite", "create", "--email=alice@example.com", "--role=member"},
		{"user-invite", "create", "--from-file=" + inviteFile},
		{"user-invite", "get", "inv1"},
		{"user-invite", "resend", "inv1"},
		{"user-invite", "delete", "inv1"},
	}
	for _, cmd := range cmds {
		runTestCommand(t, ts, cmd...)
	}

	want := []requestRecord{
		{method: "GET", path: "/api/v2/tailnet/example.com/user-invites"},
		{method: "POST", path: "/api/v2/tailnet/example.com/user-invites", body: `[{"email":"alice@example.com","role":"member"}]`},
		{method: "POST", path: "/api/v2/tailnet/example.com/user-invites", body: `[{"email":"bob@example.com","role":"member"}]`},
		{method: "GET", path: "/api/v2/user-invites/inv1"},
		{method: "POST", path: "/api/v2/user-invites/inv1/resend"},
		{method: "DELETE", path: "/api/v2/user-invites/inv1"},
	}
	if !equalRecords(got, want) {
		t.Fatalf("requests = %#v", got)
	}
}

func TestDeviceInviteCommands(t *testing.T) {
	acceptFile := writeTempFile(t, t.TempDir(), "accept.json", `[{"invite":"https://login.tailscale.com/admin/invite/dev1"}]`)
	var got []requestRecord
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, readRequestRecord(t, r))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/device/n1/device-invites":
			w.Write([]byte(`[{"id":"dev1","email":"alice@example.com","deviceId":123,"inviteUrl":"https://login.tailscale.com/a/dev1"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/device/n1/device-invites":
			w.Write([]byte(`[{"id":"dev2","email":"bob@example.com","deviceId":123}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/device-invites/dev1":
			w.Write([]byte(`{"id":"dev1","email":"alice@example.com","deviceId":123}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/device-invites/dev1/resend":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v2/device-invites/dev1":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/device-invites/-/accept":
			w.Write([]byte(`{"accepted":true}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	cmds := [][]string{
		{"device", "invites", "list", "n1"},
		{"device", "invite", "create", "--email=bob@example.com", "--multi-use", "--allow-exit-node", "n1"},
		{"device-invite", "get", "dev1"},
		{"device-invite", "resend", "dev1"},
		{"device-invite", "delete", "dev1"},
		{"device-invite", "accept", "https://login.tailscale.com/admin/invite/dev1"},
		{"device-invite", "accept", "--from-file=" + acceptFile},
	}
	for _, cmd := range cmds {
		runTestCommand(t, ts, cmd...)
	}

	want := []requestRecord{
		{method: "GET", path: "/api/v2/device/n1/device-invites"},
		{method: "POST", path: "/api/v2/device/n1/device-invites", body: `[{"allowExitNode":true,"email":"bob@example.com","multiUse":true}]`},
		{method: "GET", path: "/api/v2/device-invites/dev1"},
		{method: "POST", path: "/api/v2/device-invites/dev1/resend"},
		{method: "DELETE", path: "/api/v2/device-invites/dev1"},
		{method: "POST", path: "/api/v2/device-invites/-/accept", body: `[{"invite":"https://login.tailscale.com/admin/invite/dev1"}]`},
		{method: "POST", path: "/api/v2/device-invites/-/accept", body: `[{"invite":"https://login.tailscale.com/admin/invite/dev1"}]`},
	}
	if !equalRecords(got, want) {
		t.Fatalf("requests = %#v", got)
	}
}

type requestRecord struct {
	method string
	path   string
	query  string
	body   string
}

func readRequestRecord(t *testing.T, r *http.Request) requestRecord {
	t.Helper()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return requestRecord{
		method: r.Method,
		path:   r.URL.Path,
		query:  r.URL.RawQuery,
		body:   string(body),
	}
}

func runTestCommand(t *testing.T, ts *httptest.Server, cmd ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	args := append([]string{"--base-url=" + ts.URL, "--tailnet=example.com", "--api-key=tskey-api-test"}, cmd...)
	if err := run(context.Background(), args, &out, &errOut, emptyEnv, ts.Client()); err != nil {
		t.Fatalf("%v: %v", cmd, err)
	}
	return out.String()
}

func writeTempFile(t *testing.T, dir, name, contents string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func equalRecords(a, b []requestRecord) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func emptyEnv(string) (string, bool) { return "", false }
