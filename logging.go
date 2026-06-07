package main

import (
	"context"
	"errors"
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
		if len(args) < 2 || args[1] != "get" {
			return errors.New("usage: tsadm logs stream get [--json] configuration|network")
		}
		jsonOut, rest, err := parseJSONLeaf("logs stream get", args[2:])
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: tsadm logs stream get [--json] configuration|network")
		}
		cfg, err := api.client.Logging().LogstreamConfiguration(ctx, tsclient.LogType(rest[0]))
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, cfg)
		}
		return writeLogstreamConfig(stdout, cfg)
	case "aws-external-id":
		if len(args) < 2 || args[1] != "get-or-create" {
			return errors.New("usage: tsadm logs aws-external-id get-or-create [--reusable]")
		}
		fs := newLeafFlagSet("logs aws-external-id get-or-create")
		reusable := fs.Bool("reusable", false, "create a reusable external ID")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("usage: tsadm logs aws-external-id get-or-create [--reusable] [--json]")
		}
		id, err := api.client.Logging().CreateOrGetAwsExternalId(ctx, *reusable)
		if err != nil {
			return err
		}
		if *jsonOut {
			return writeJSON(stdout, id)
		}
		return writeAWSExternalID(stdout, id)
	default:
		return fmt.Errorf("unknown logs command %q", args[0])
	}
}

func writeLogstreamConfig(w io.Writer, cfg *tsclient.LogstreamConfiguration) error {
	if cfg == nil {
		return writeKV(w, nil)
	}
	return writeKV(w, [][2]string{
		{"Log Type", string(cfg.LogType)},
		{"Destination", string(cfg.DestinationType)},
		{"URL", cfg.URL},
		{"User", cfg.User},
		{"Upload Period Minutes", fmt.Sprint(cfg.UploadPeriodMinutes)},
		{"Compression", string(cfg.CompressionFormat)},
		{"S3 Bucket", cfg.S3Bucket},
		{"S3 Region", cfg.S3Region},
		{"GCS Bucket", cfg.GCSBucket},
	})
}

func writeAWSExternalID(w io.Writer, id *tsclient.AWSExternalID) error {
	if id == nil {
		return writeKV(w, nil)
	}
	return writeKV(w, [][2]string{
		{"External ID", id.ExternalID},
		{"Tailscale AWS Account ID", id.TailscaleAWSAccountID},
	})
}
