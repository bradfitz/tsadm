package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/tailscale/hujson"
)

func runPolicy(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm policy get [--json]")
	}
	switch args[0] {
	case "get":
		fs := flag.NewFlagSet("policy get", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		asJSON := fs.Bool("json", false, "convert HUJSON policy to JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("usage: tsadm policy get [--json]")
		}
		acl, err := api.client.PolicyFile().Raw(ctx)
		if err != nil {
			return err
		}
		body := []byte(acl.HuJSON)
		if *asJSON {
			body, err = hujson.Standardize(body)
			if err != nil {
				return fmt.Errorf("convert policy HUJSON to JSON: %w", err)
			}
			var pretty bytes.Buffer
			if err := json.Indent(&pretty, body, "", "  "); err != nil {
				return fmt.Errorf("format policy JSON: %w", err)
			}
			body = append(bytes.TrimRight(pretty.Bytes(), "\n"), '\n')
		}
		_, err = stdout.Write(body)
		return err
	default:
		return fmt.Errorf("unknown policy command %q", args[0])
	}
}
