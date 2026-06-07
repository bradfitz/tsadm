package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runKeys(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm key list|get|create|delete")
	}
	switch args[0] {
	case "list":
		fs := newLeafFlagSet("key list")
		userOnly := fs.Bool("user-only", false, "only list keys owned by the authenticating user")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("usage: tsadm key list [--user-only] [--json]")
		}
		keys, err := api.client.Keys().List(ctx, !*userOnly)
		if err != nil {
			return err
		}
		if *jsonOut {
			return writeJSON(stdout, keys)
		}
		return writeKeyList(stdout, keys)
	case "get":
		jsonOut, rest, err := parseJSONLeaf("key get", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: tsadm key get [--json] <key-id>")
		}
		key, err := api.client.Keys().Get(ctx, rest[0])
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, key)
		}
		return writeKey(stdout, key)
	case "create":
		fs := newLeafFlagSet("key create")
		fromFile := fs.String("from-file", "", "read CreateKeyRequest JSON from path")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 || *fromFile == "" {
			return errors.New("usage: tsadm key create --from-file=file [--json]")
		}
		var req tsclient.CreateKeyRequest
		if err := readJSONInput(*fromFile, &req); err != nil {
			return err
		}
		key, err := api.client.Keys().CreateAuthKey(ctx, req)
		if err != nil {
			return err
		}
		if *jsonOut {
			return writeJSON(stdout, key)
		}
		return writeKey(stdout, key)
	case "delete":
		if len(args) != 2 {
			return errors.New("usage: tsadm key delete <key-id>")
		}
		if err := api.client.Keys().Delete(ctx, args[1]); err != nil {
			return err
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown key command %q", args[0])
	}
}

func writeKeyList(w io.Writer, keys []tsclient.Key) error {
	rows := make([][]string, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, []string{
			k.ID,
			firstNonEmpty(k.KeyType, "auth"),
			k.Description,
			formatTime(k.Created),
			formatTime(k.Expires),
			yesNo(!k.Revoked.IsZero()),
		})
	}
	return writeTable(w, []string{"ID", "TYPE", "DESCRIPTION", "CREATED", "EXPIRES", "REVOKED"}, rows)
}

func writeKey(w io.Writer, k *tsclient.Key) error {
	if k == nil {
		return writeKV(w, nil)
	}
	return writeKV(w, [][2]string{
		{"ID", k.ID},
		{"Type", firstNonEmpty(k.KeyType, "auth")},
		{"Description", k.Description},
		{"Key", k.Key},
		{"Created", formatTime(k.Created)},
		{"Updated", formatTime(k.Updated)},
		{"Expires", formatTime(k.Expires)},
		{"Revoked", formatTime(k.Revoked)},
		{"Invalid", yesNo(k.Invalid)},
		{"User ID", k.UserID},
		{"Scopes", join(k.Scopes)},
		{"Tags", join(k.Tags)},
	})
}
