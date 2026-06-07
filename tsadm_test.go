package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
		"devices", "get", "n123",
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
		{"device", "tags", "set", "n1", "tag:prod"},
		{"device", "routes", "list", "n1"},
		{"device", "routes", "set", "n1", "10.0.0.0/24"},
		{"device", "attrs", "get", "n1"},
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
		"POST /api/v2/device/n1/tags",
		"GET /api/v2/device/n1/routes",
		"POST /api/v2/device/n1/routes",
		"GET /api/v2/device/n1/attributes",
	}
	if !equalStrings(paths, wantPaths) {
		t.Fatalf("paths = %#v", paths)
	}
	wantBodies := []string{
		"",
		`{"authorized":true}`,
		`{"authorized":false}`,
		`{"name":"new-name"}`,
		`{"tags":["tag:prod"]}`,
		"",
		`{"routes":["10.0.0.0/24"]}`,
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
		{"keys", "list"},
		{"dns", "nameservers", "list"},
		{"users", "list"},
		{"settings", "get"},
		{"contacts", "get"},
		{"webhooks", "list"},
		{"services", "list"},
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
