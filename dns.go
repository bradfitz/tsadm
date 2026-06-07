package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runDNS(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm dns nameservers|preferences|searchpaths|split|config")
	}
	switch args[0] {
	case "nameservers":
		if len(args) < 2 {
			return errors.New("usage: tsadm dns nameservers list|set")
		}
		switch args[1] {
		case "list":
			if len(args) != 2 {
				return errors.New("usage: tsadm dns nameservers list")
			}
			ns, err := api.client.DNS().Nameservers(ctx)
			if err != nil {
				return err
			}
			return writeJSON(stdout, ns)
		case "set":
			if err := api.client.DNS().SetNameservers(ctx, args[2:]); err != nil {
				return err
			}
			return writeOK(stdout)
		default:
			return fmt.Errorf("unknown dns nameservers command %q", args[1])
		}
	case "preferences":
		if len(args) < 2 {
			return errors.New("usage: tsadm dns preferences get|set")
		}
		switch args[1] {
		case "get":
			prefs, err := api.client.DNS().Preferences(ctx)
			if err != nil {
				return err
			}
			return writeJSON(stdout, prefs)
		case "set":
			fs := flag.NewFlagSet("dns preferences set", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			fromFile := fs.String("from-file", "", "read DNSPreferences JSON from path")
			if err := fs.Parse(args[2:]); err != nil {
				return err
			}
			if fs.NArg() != 0 || *fromFile == "" {
				return errors.New("usage: tsadm dns preferences set --from-file=file")
			}
			var prefs tsclient.DNSPreferences
			if err := readJSONInput(*fromFile, &prefs); err != nil {
				return err
			}
			if err := api.client.DNS().SetPreferences(ctx, prefs); err != nil {
				return err
			}
			return writeOK(stdout)
		default:
			return fmt.Errorf("unknown dns preferences command %q", args[1])
		}
	case "searchpaths":
		if len(args) < 2 {
			return errors.New("usage: tsadm dns searchpaths list|set")
		}
		switch args[1] {
		case "list":
			paths, err := api.client.DNS().SearchPaths(ctx)
			if err != nil {
				return err
			}
			return writeJSON(stdout, paths)
		case "set":
			if err := api.client.DNS().SetSearchPaths(ctx, args[2:]); err != nil {
				return err
			}
			return writeOK(stdout)
		default:
			return fmt.Errorf("unknown dns searchpaths command %q", args[1])
		}
	case "split":
		if len(args) < 2 {
			return errors.New("usage: tsadm dns split get|set|update")
		}
		switch args[1] {
		case "get":
			split, err := api.client.DNS().SplitDNS(ctx)
			if err != nil {
				return err
			}
			return writeJSON(stdout, split)
		case "set", "update":
			fs := flag.NewFlagSet("dns split "+args[1], flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			fromFile := fs.String("from-file", "", "read SplitDNSRequest JSON from path")
			if err := fs.Parse(args[2:]); err != nil {
				return err
			}
			if fs.NArg() != 0 || *fromFile == "" {
				return errors.New("usage: tsadm dns split " + args[1] + " --from-file=file")
			}
			var req tsclient.SplitDNSRequest
			if err := readJSONInput(*fromFile, &req); err != nil {
				return err
			}
			if args[1] == "set" {
				if err := api.client.DNS().SetSplitDNS(ctx, req); err != nil {
					return err
				}
				return writeOK(stdout)
			}
			resp, err := api.client.DNS().UpdateSplitDNS(ctx, req)
			if err != nil {
				return err
			}
			return writeJSON(stdout, resp)
		default:
			return fmt.Errorf("unknown dns split command %q", args[1])
		}
	case "config":
		if len(args) < 2 {
			return errors.New("usage: tsadm dns config get|set")
		}
		switch args[1] {
		case "get":
			cfg, err := api.client.DNS().Configuration(ctx)
			if err != nil {
				return err
			}
			return writeJSON(stdout, cfg)
		case "set":
			fs := flag.NewFlagSet("dns config set", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			fromFile := fs.String("from-file", "", "read DNSConfiguration JSON from path")
			if err := fs.Parse(args[2:]); err != nil {
				return err
			}
			if fs.NArg() != 0 || *fromFile == "" {
				return errors.New("usage: tsadm dns config set --from-file=file")
			}
			var cfg tsclient.DNSConfiguration
			if err := readJSONInput(*fromFile, &cfg); err != nil {
				return err
			}
			if err := api.client.DNS().SetConfiguration(ctx, cfg); err != nil {
				return err
			}
			return writeOK(stdout)
		default:
			return fmt.Errorf("unknown dns config command %q", args[1])
		}
	default:
		return fmt.Errorf("unknown dns command %q", args[0])
	}
}
