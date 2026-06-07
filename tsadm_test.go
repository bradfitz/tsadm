package main

import (
	"bytes"
	"context"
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

func emptyEnv(string) (string, bool) { return "", false }
