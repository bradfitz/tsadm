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
		return errors.New("usage: tsadm policy get|set|validate")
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
		if *asJSON || api.json {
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
	case "set":
		fs := flag.NewFlagSet("policy set", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fromFile := fs.String("from-file", "", "read policy file from path; - or empty reads stdin")
		etag := fs.String("etag", "", "optional policy ETag for If-Match")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("usage: tsadm policy set [--from-file=file] [--etag=etag]")
		}
		body, err := readInputFile(*fromFile)
		if err != nil {
			return err
		}
		if err := api.client.PolicyFile().Set(ctx, string(body), *etag); err != nil {
			return err
		}
		return writeOK(stdout)
	case "validate":
		fs := flag.NewFlagSet("policy validate", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fromFile := fs.String("from-file", "", "read policy file from path; - or empty reads stdin")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("usage: tsadm policy validate [--from-file=file]")
		}
		body, err := readInputFile(*fromFile)
		if err != nil {
			return err
		}
		if err := api.client.PolicyFile().Validate(ctx, string(body)); err != nil {
			return err
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown policy command %q", args[0])
	}
}
