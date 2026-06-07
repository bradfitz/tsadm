package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runServices(ctx context.Context, api *apiClient, noun string, args []string, stdout io.Writer) error {
	if noun == "services" {
		if len(args) != 1 || args[0] != "list" {
			return errors.New("usage: tsadm services list")
		}
		services, err := api.client.Services().List(ctx)
		if err != nil {
			return err
		}
		if api.json {
			return writeJSON(stdout, services)
		}
		return writeServiceList(stdout, services)
	}
	if len(args) != 2 || args[0] != "get" {
		return errors.New("usage: tsadm service get <service-name>")
	}
	service, err := api.client.Services().Get(ctx, args[1])
	if err != nil {
		return err
	}
	if service == nil {
		return fmt.Errorf("service %q not found", args[1])
	}
	if api.json {
		return writeJSON(stdout, service)
	}
	return writeService(stdout, service)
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
