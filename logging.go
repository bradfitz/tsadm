package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runLogs(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm logs stream|aws-external-id")
	}
	switch args[0] {
	case "stream":
		if len(args) != 3 || args[1] != "get" {
			return errors.New("usage: tsadm logs stream get configuration|network")
		}
		cfg, err := api.client.Logging().LogstreamConfiguration(ctx, tsclient.LogType(args[2]))
		if err != nil {
			return err
		}
		return writeJSON(stdout, cfg)
	case "aws-external-id":
		if len(args) < 2 || args[1] != "get-or-create" {
			return errors.New("usage: tsadm logs aws-external-id get-or-create [--reusable]")
		}
		fs := flag.NewFlagSet("logs aws-external-id get-or-create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		reusable := fs.Bool("reusable", false, "create a reusable external ID")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("usage: tsadm logs aws-external-id get-or-create [--reusable]")
		}
		id, err := api.client.Logging().CreateOrGetAwsExternalId(ctx, *reusable)
		if err != nil {
			return err
		}
		return writeJSON(stdout, id)
	default:
		return fmt.Errorf("unknown logs command %q", args[0])
	}
}
