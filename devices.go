package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runDevice(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm devices list|get|delete|authorize|deauthorize|rename|tags|routes|attrs")
	}
	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("devices list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		all := fs.Bool("all", false, "include all device fields")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("usage: tsadm devices list [--all]")
		}
		var devices []tsclient.Device
		var err error
		if *all {
			devices, err = api.client.Devices().ListWithAllFields(ctx)
		} else {
			devices, err = api.client.Devices().List(ctx)
		}
		if err != nil {
			return err
		}
		return writeJSON(stdout, devices)
	case "get":
		fs := flag.NewFlagSet("device get", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		all := fs.Bool("all", false, "include all device fields")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return errors.New("usage: tsadm device get [--all] <device-id>")
		}
		var dev *tsclient.Device
		var err error
		if *all {
			dev, err = api.client.Devices().GetWithAllFields(ctx, fs.Arg(0))
		} else {
			dev, err = api.client.Devices().Get(ctx, fs.Arg(0))
		}
		if err != nil {
			return err
		}
		return writeJSON(stdout, dev)
	case "delete":
		if len(args) != 2 {
			return errors.New("usage: tsadm device delete <device-id>")
		}
		if err := api.client.Devices().Delete(ctx, args[1]); err != nil {
			return err
		}
		return writeOK(stdout)
	case "authorize":
		if len(args) != 2 {
			return errors.New("usage: tsadm device authorize <device-id>")
		}
		if err := api.client.Devices().SetAuthorized(ctx, args[1], true); err != nil {
			return err
		}
		return writeOK(stdout)
	case "deauthorize":
		if len(args) != 2 {
			return errors.New("usage: tsadm device deauthorize <device-id>")
		}
		if err := api.client.Devices().SetAuthorized(ctx, args[1], false); err != nil {
			return err
		}
		return writeOK(stdout)
	case "rename":
		if len(args) != 3 {
			return errors.New("usage: tsadm device rename <device-id> <name>")
		}
		if err := api.client.Devices().SetName(ctx, args[1], args[2]); err != nil {
			return err
		}
		return writeOK(stdout)
	case "tags":
		if len(args) < 3 || args[1] != "set" {
			return errors.New("usage: tsadm device tags set <device-id> [tag...]")
		}
		if err := api.client.Devices().SetTags(ctx, args[2], args[3:]); err != nil {
			return err
		}
		return writeOK(stdout)
	case "routes":
		if len(args) < 3 {
			return errors.New("usage: tsadm device routes list|set <device-id> [route...]")
		}
		switch args[1] {
		case "list":
			if len(args) != 3 {
				return errors.New("usage: tsadm device routes list <device-id>")
			}
			routes, err := api.client.Devices().SubnetRoutes(ctx, args[2])
			if err != nil {
				return err
			}
			return writeJSON(stdout, routes)
		case "set":
			if err := api.client.Devices().SetSubnetRoutes(ctx, args[2], args[3:]); err != nil {
				return err
			}
			return writeOK(stdout)
		default:
			return fmt.Errorf("unknown device routes command %q", args[1])
		}
	case "attrs":
		if len(args) != 3 || args[1] != "get" {
			return errors.New("usage: tsadm device attrs get <device-id>")
		}
		attrs, err := api.client.Devices().GetPostureAttributes(ctx, args[2])
		if err != nil {
			return err
		}
		return writeJSON(stdout, attrs)
	default:
		return fmt.Errorf("unknown device command %q", args[0])
	}
}
