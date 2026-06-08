package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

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
			jsonOut, rest, err := parseJSONLeaf("dns nameservers list", args[2:])
			if err != nil {
				return err
			}
			if len(rest) != 0 {
				return errors.New("usage: tsadm dns nameservers list [--json]")
			}
			ns, err := api.client.DNS().Nameservers(ctx)
			if err != nil {
				return err
			}
			if jsonOut {
				return writeJSON(stdout, ns)
			}
			return writeStringList(stdout, "NAMESERVER", ns)
		case "set":
			fs := newLeafFlagSet("dns nameservers set")
			fromFile := fs.String("from-file", "", "read nameservers JSON from path")
			if err := fs.Parse(args[2:]); err != nil {
				return err
			}
			var nameservers []string
			if *fromFile != "" {
				if fs.NArg() != 0 {
					return errors.New("usage: tsadm dns nameservers set [--from-file=file] [addr...]")
				}
				var err error
				nameservers, err = readStringSliceJSONInput(*fromFile, "dns")
				if err != nil {
					return err
				}
			} else {
				nameservers = fs.Args()
			}
			if err := api.client.DNS().SetNameservers(ctx, nameservers); err != nil {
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
			jsonOut, rest, err := parseJSONLeaf("dns preferences get", args[2:])
			if err != nil {
				return err
			}
			if len(rest) != 0 {
				return errors.New("usage: tsadm dns preferences get [--json]")
			}
			prefs, err := api.client.DNS().Preferences(ctx)
			if err != nil {
				return err
			}
			if jsonOut {
				return writeJSON(stdout, prefs)
			}
			return writeKV(stdout, [][2]string{{"MagicDNS", yesNo(prefs.MagicDNS)}})
		case "set":
			fs := newLeafFlagSet("dns preferences set")
			fromFile := fs.String("from-file", "", "read DNSPreferences JSON from path")
			magicDNS := fs.Bool("magic-dns", false, "enable or disable MagicDNS")
			if err := fs.Parse(args[2:]); err != nil {
				return err
			}
			if fs.NArg() != 0 {
				return errors.New("usage: tsadm dns preferences set (--magic-dns=true|false | --from-file=file)")
			}
			var prefs tsclient.DNSPreferences
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) {
				set[f.Name] = true
			})
			if *fromFile != "" {
				if len(set) != 1 {
					return errors.New("usage: tsadm dns preferences set (--magic-dns=true|false | --from-file=file)")
				}
				if err := readJSONInput(*fromFile, &prefs); err != nil {
					return err
				}
			} else {
				if !set["magic-dns"] {
					return errors.New("usage: tsadm dns preferences set (--magic-dns=true|false | --from-file=file)")
				}
				prefs.MagicDNS = *magicDNS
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
			jsonOut, rest, err := parseJSONLeaf("dns searchpaths list", args[2:])
			if err != nil {
				return err
			}
			if len(rest) != 0 {
				return errors.New("usage: tsadm dns searchpaths list [--json]")
			}
			paths, err := api.client.DNS().SearchPaths(ctx)
			if err != nil {
				return err
			}
			if jsonOut {
				return writeJSON(stdout, paths)
			}
			return writeStringList(stdout, "SEARCH PATH", paths)
		case "set":
			fs := newLeafFlagSet("dns searchpaths set")
			fromFile := fs.String("from-file", "", "read search paths JSON from path")
			if err := fs.Parse(args[2:]); err != nil {
				return err
			}
			var paths []string
			if *fromFile != "" {
				if fs.NArg() != 0 {
					return errors.New("usage: tsadm dns searchpaths set [--from-file=file] [domain...]")
				}
				var err error
				paths, err = readStringSliceJSONInput(*fromFile, "searchPaths")
				if err != nil {
					return err
				}
			} else {
				paths = fs.Args()
			}
			if err := api.client.DNS().SetSearchPaths(ctx, paths); err != nil {
				return err
			}
			return writeOK(stdout)
		default:
			return fmt.Errorf("unknown dns searchpaths command %q", args[1])
		}
	case "split":
		if len(args) < 2 {
			return errors.New("usage: tsadm dns split get|set|update|patch|delete-domain")
		}
		switch args[1] {
		case "get":
			jsonOut, rest, err := parseJSONLeaf("dns split get", args[2:])
			if err != nil {
				return err
			}
			if len(rest) != 0 {
				return errors.New("usage: tsadm dns split get [--json]")
			}
			split, err := api.client.DNS().SplitDNS(ctx)
			if err != nil {
				return err
			}
			if jsonOut {
				return writeJSON(stdout, split)
			}
			return writeSplitDNS(stdout, split)
		case "set", "update":
			fs := newLeafFlagSet("dns split " + args[1])
			fromFile := fs.String("from-file", "", "read SplitDNSRequest JSON from path")
			jsonOut := fs.Bool("json", false, "emit JSON")
			if err := fs.Parse(args[2:]); err != nil {
				return err
			}
			if fs.NArg() != 0 || *fromFile == "" {
				return errors.New("usage: tsadm dns split " + args[1] + " --from-file=file [--json]")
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
			if *jsonOut {
				return writeJSON(stdout, resp)
			}
			return writeSplitDNS(stdout, resp)
		case "patch":
			jsonOut, req, err := parseDNSSplitPatch(args[2:])
			if err != nil {
				return err
			}
			resp, err := api.client.DNS().UpdateSplitDNS(ctx, req)
			if err != nil {
				return err
			}
			if jsonOut {
				return writeJSON(stdout, resp)
			}
			return writeSplitDNS(stdout, resp)
		case "delete-domain":
			if len(args) != 3 {
				return errors.New("usage: tsadm dns split delete-domain <domain>")
			}
			resp, err := api.client.DNS().UpdateSplitDNS(ctx, tsclient.SplitDNSRequest{args[2]: nil})
			if err != nil {
				return err
			}
			return writeSplitDNS(stdout, resp)
		default:
			return fmt.Errorf("unknown dns split command %q", args[1])
		}
	case "config":
		if len(args) < 2 {
			return errors.New("usage: tsadm dns config get|set")
		}
		switch args[1] {
		case "get":
			jsonOut, rest, err := parseJSONLeaf("dns config get", args[2:])
			if err != nil {
				return err
			}
			if len(rest) != 0 {
				return errors.New("usage: tsadm dns config get [--json]")
			}
			cfg, err := api.client.DNS().Configuration(ctx)
			if err != nil {
				return err
			}
			if jsonOut {
				return writeJSON(stdout, cfg)
			}
			return writeDNSConfig(stdout, cfg)
		case "set":
			fs := newLeafFlagSet("dns config set")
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

func writeStringList(w io.Writer, header string, vals []string) error {
	rows := make([][]string, 0, len(vals))
	for _, v := range vals {
		rows = append(rows, []string{v})
	}
	return writeTable(w, []string{header}, rows)
}

func parseDNSSplitPatch(args []string) (bool, tsclient.SplitDNSRequest, error) {
	fs := newLeafFlagSet("dns split patch")
	jsonOut := fs.Bool("json", false, "emit JSON")
	domain := fs.String("domain", "", "domain to update")
	var nameservers stringSliceFlag
	fs.Var(&nameservers, "nameserver", "nameserver for domain; may be repeated or comma-separated")
	if err := fs.Parse(args); err != nil {
		return false, nil, err
	}
	if fs.NArg() != 0 || *domain == "" || len(nameservers) == 0 {
		return false, nil, errors.New("usage: tsadm dns split patch [--json] --domain=domain --nameserver=addr...")
	}
	return *jsonOut, tsclient.SplitDNSRequest{*domain: []string(nameservers)}, nil
}

type stringSliceFlag []string

func (f *stringSliceFlag) String() string {
	return strings.Join(*f, ",")
}

func (f *stringSliceFlag) Set(s string) error {
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		*f = append(*f, part)
	}
	return nil
}

func writeSplitDNS(w io.Writer, split map[string][]string) error {
	rows := make([][]string, 0, len(split))
	for _, domain := range sortedMapKeys(split) {
		rows = append(rows, []string{domain, join(split[domain])})
	}
	return writeTable(w, []string{"DOMAIN", "NAMESERVERS"}, rows)
}

func writeDNSConfig(w io.Writer, cfg *tsclient.DNSConfiguration) error {
	if cfg == nil {
		return writeKV(w, nil)
	}
	ns := make([]string, 0, len(cfg.Nameservers))
	for _, resolver := range cfg.Nameservers {
		ns = append(ns, resolver.Address)
	}
	return writeKV(w, [][2]string{
		{"Nameservers", join(ns)},
		{"Search Paths", join(cfg.SearchPaths)},
		{"MagicDNS", yesNo(cfg.Preferences.MagicDNS)},
		{"Override Local DNS", yesNo(cfg.Preferences.OverrideLocalDNS)},
		{"Split DNS Domains", fmt.Sprint(len(cfg.SplitDNS))},
	})
}
