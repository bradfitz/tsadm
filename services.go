package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runServices(ctx context.Context, api *apiClient, noun string, args []string, stdout io.Writer) error {
	if len(args) >= 1 && args[0] == "list" {
		jsonOut, rest, err := parseJSONLeaf("service list", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 0 {
			return errors.New("usage: tsadm service list [--json]")
		}
		services, err := api.client.Services().List(ctx)
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, services)
		}
		return writeServiceList(stdout, services)
	}
	if len(args) == 0 {
		return fmt.Errorf("usage: tsadm %s list|get|set|delete", noun)
	}
	switch args[0] {
	case "get":
		jsonOut, rest, err := parseJSONLeaf("service get", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: tsadm service get [--json] <service-name>")
		}
		service, err := api.client.Services().Get(ctx, rest[0])
		if err != nil {
			return err
		}
		if service == nil {
			return fmt.Errorf("service %q not found", rest[0])
		}
		if jsonOut {
			return writeJSON(stdout, service)
		}
		return writeService(stdout, service)
	case "set":
		fs := newLeafFlagSet("service set")
		fromFile := fs.String("from-file", "", "read Service JSON from path")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 || *fromFile == "" {
			return errors.New("usage: tsadm service set --from-file=file <service-name>")
		}
		var service tsclient.Service
		if err := readJSONInput(*fromFile, &service); err != nil {
			return err
		}
		if service.Name != "" && service.Name != fs.Arg(0) {
			return fmt.Errorf("service file names %q, command names %q", service.Name, fs.Arg(0))
		}
		service.Name = fs.Arg(0)
		if err := api.client.Services().CreateOrUpdate(ctx, service); err != nil {
			return err
		}
		return writeOK(stdout)
	case "delete":
		if len(args) != 2 {
			return errors.New("usage: tsadm service delete <service-name>")
		}
		if err := api.client.Services().Delete(ctx, args[1]); err != nil {
			return err
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown service command %q", args[0])
	}
}

func writeServiceList(w io.Writer, services []tsclient.Service) error {
	rows := make([][]string, 0, len(services))
	for _, svc := range services {
		rows = append(rows, []string{svc.Name, join(svc.Addrs), join(svc.Ports), join(svc.Tags), svc.Comment})
	}
	return writeTable(w, []string{"NAME", "ADDRS", "PORTS", "TAGS", "COMMENT"}, rows)
}

func writeService(w io.Writer, svc *tsclient.Service) error {
	if svc == nil {
		return writeKV(w, nil)
	}
	return writeKV(w, [][2]string{
		{"Name", svc.Name},
		{"Addresses", join(svc.Addrs)},
		{"Ports", join(svc.Ports)},
		{"Tags", join(svc.Tags)},
		{"Comment", svc.Comment},
	})
}
