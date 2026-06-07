package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runKeys(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm keys list|get|create|delete")
	}
	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("keys list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		all := fs.Bool("all", false, "include expired and revoked keys")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("usage: tsadm keys list [--all]")
		}
		keys, err := api.client.Keys().List(ctx, *all)
		if err != nil {
			return err
		}
		return writeJSON(stdout, keys)
	case "get":
		if len(args) != 2 {
			return errors.New("usage: tsadm key get <key-id>")
		}
		key, err := api.client.Keys().Get(ctx, args[1])
		if err != nil {
			return err
		}
		return writeJSON(stdout, key)
	case "create":
		fs := flag.NewFlagSet("key create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fromFile := fs.String("from-file", "", "read CreateKeyRequest JSON from path")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 || *fromFile == "" {
			return errors.New("usage: tsadm key create --from-file=file")
		}
		var req tsclient.CreateKeyRequest
		if err := readJSONInput(*fromFile, &req); err != nil {
			return err
		}
		key, err := api.client.Keys().CreateAuthKey(ctx, req)
		if err != nil {
			return err
		}
		return writeJSON(stdout, key)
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
