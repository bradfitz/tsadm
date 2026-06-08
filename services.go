package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"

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
		return fmt.Errorf("usage: tsadm %s list|get|set|delete|devices|device", noun)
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
	case "devices":
		return runServiceDevices(ctx, api, args[1:], stdout)
	case "device":
		return runServiceDevice(ctx, api, args[1:], stdout)
	default:
		return fmt.Errorf("unknown service command %q", args[0])
	}
}

func runServiceDevices(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] != "list" {
		return errors.New("usage: tsadm service devices list [--json] <service-name>")
	}
	jsonOut, rest, err := parseJSONLeaf("service devices list", args[1:])
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return errors.New("usage: tsadm service devices list [--json] <service-name>")
	}
	var resp serviceDevicesResponse
	if err := api.doJSON(ctx, http.MethodGet, []string{"tailnet", api.cfg.tailnet, "vip-services", rest[0], "devices"}, nil, &resp); err != nil {
		return err
	}
	if jsonOut {
		return writeJSON(stdout, resp)
	}
	return writeServiceDevices(stdout, resp.Devices)
}

func runServiceDevice(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) < 2 || args[0] != "approval" {
		return errors.New("usage: tsadm service device approval get|set")
	}
	switch args[1] {
	case "get":
		jsonOut, rest, err := parseJSONLeaf("service device approval get", args[2:])
		if err != nil {
			return err
		}
		if len(rest) != 2 {
			return errors.New("usage: tsadm service device approval get [--json] <service-name> <device-id>")
		}
		var approval serviceDeviceApproval
		if err := api.doJSON(ctx, http.MethodGet, []string{"tailnet", api.cfg.tailnet, "vip-services", rest[0], "devices", rest[1], "approval"}, nil, &approval); err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, approval)
		}
		return writeServiceDeviceApproval(stdout, &approval)
	case "set":
		fs := newLeafFlagSet("service device approval set")
		approved := fs.Bool("approved", false, "approve or unapprove the device for the service")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		approvedSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "approved" {
				approvedSet = true
			}
		})
		if fs.NArg() != 2 || !approvedSet {
			return errors.New("usage: tsadm service device approval set --approved=true|false <service-name> <device-id>")
		}
		body := serviceDeviceApproval{Approved: *approved}
		if err := api.doJSON(ctx, http.MethodPatch, []string{"tailnet", api.cfg.tailnet, "vip-services", fs.Arg(0), "devices", fs.Arg(1), "approval"}, body, nil); err != nil {
			return err
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown service device approval command %q", args[1])
	}
}

type serviceDevicesResponse struct {
	Devices []serviceDevice `json:"devices"`
}

type serviceDevice struct {
	ID         string   `json:"id,omitempty"`
	NodeID     string   `json:"nodeId,omitempty"`
	Name       string   `json:"name,omitempty"`
	Hostname   string   `json:"hostname,omitempty"`
	User       string   `json:"user,omitempty"`
	Addresses  []string `json:"addresses,omitempty"`
	Approved   bool     `json:"approved"`
	Online     bool     `json:"online,omitempty"`
	OS         string   `json:"os,omitempty"`
	ServiceIPs []string `json:"serviceIPs,omitempty"`
}

type serviceDeviceApproval struct {
	Approved bool `json:"approved"`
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

func writeServiceDevices(w io.Writer, devices []serviceDevice) error {
	rows := make([][]string, 0, len(devices))
	for _, dev := range devices {
		rows = append(rows, []string{
			firstNonEmpty(dev.NodeID, dev.ID),
			firstNonEmpty(dev.Name, dev.Hostname),
			dev.User,
			join(dev.Addresses),
			yesNo(dev.Approved),
			onlineStatus(dev.Online),
		})
	}
	return writeTable(w, []string{"NODE ID", "NAME", "USER", "ADDRS", "APPROVED", "STATUS"}, rows)
}

func writeServiceDeviceApproval(w io.Writer, approval *serviceDeviceApproval) error {
	if approval == nil {
		return writeKV(w, nil)
	}
	return writeKV(w, [][2]string{{"Approved", yesNo(approval.Approved)}})
}
