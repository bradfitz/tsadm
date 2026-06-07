package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runSettings(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm settings get|patch")
	}
	switch args[0] {
	case "get":
		settings, err := api.client.TailnetSettings().Get(ctx)
		if err != nil {
			return err
		}
		return writeJSON(stdout, settings)
	case "patch":
		fs := flag.NewFlagSet("settings patch", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fromFile := fs.String("from-file", "", "read UpdateTailnetSettingsRequest JSON from path")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 || *fromFile == "" {
			return errors.New("usage: tsadm settings patch --from-file=file")
		}
		var req tsclient.UpdateTailnetSettingsRequest
		if err := readJSONInput(*fromFile, &req); err != nil {
			return err
		}
		if err := api.client.TailnetSettings().Update(ctx, req); err != nil {
			return err
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown settings command %q", args[0])
	}
}
