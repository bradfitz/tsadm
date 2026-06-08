package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runDevice(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm device list|get|delete|authorize|deauthorize|rename|reset-name|expire-key|ip|tags|routes|attrs|invite|invites")
	}
	switch args[0] {
	case "list":
		fs := newLeafFlagSet("device list")
		all := fs.Bool("all", false, "include all device fields")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("usage: tsadm device list [--all] [--json]")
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
		if *jsonOut {
			return writeJSON(stdout, devices)
		}
		return writeDeviceList(stdout, devices)
	case "get":
		fs := newLeafFlagSet("device get")
		all := fs.Bool("all", false, "include all device fields")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return errors.New("usage: tsadm device get [--all] [--json] <device-id>")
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
		if *jsonOut {
			return writeJSON(stdout, dev)
		}
		return writeDevice(stdout, dev)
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
	case "reset-name":
		if len(args) != 2 {
			return errors.New("usage: tsadm device reset-name <device-id>")
		}
		if err := api.client.Devices().SetName(ctx, args[1], ""); err != nil {
			return err
		}
		return writeOK(stdout)
	case "expire-key":
		if len(args) != 2 {
			return errors.New("usage: tsadm device expire-key <device-id>")
		}
		if err := api.doJSON(ctx, http.MethodPost, []string{"device", args[1], "expire-key"}, nil, nil); err != nil {
			return err
		}
		return writeOK(stdout)
	case "ip":
		if len(args) != 4 || args[1] != "set" {
			return errors.New("usage: tsadm device ip set <device-id> <ipv4>")
		}
		if err := api.client.Devices().SetIPv4Address(ctx, args[2], args[3]); err != nil {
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
			jsonOut, rest, err := parseJSONLeaf("device routes list", args[2:])
			if err != nil {
				return err
			}
			if len(rest) != 1 {
				return errors.New("usage: tsadm device routes list [--json] <device-id>")
			}
			routes, err := api.client.Devices().SubnetRoutes(ctx, rest[0])
			if err != nil {
				return err
			}
			if jsonOut {
				return writeJSON(stdout, routes)
			}
			return writeDeviceRoutes(stdout, routes)
		case "set":
			fs := newLeafFlagSet("device routes set")
			fromFile := fs.String("from-file", "", "read routes JSON from path")
			if err := fs.Parse(args[2:]); err != nil {
				return err
			}
			var routes []string
			if *fromFile != "" {
				if fs.NArg() != 1 {
					return errors.New("usage: tsadm device routes set [--from-file=file] <device-id> [route...]")
				}
				var err error
				routes, err = readStringSliceJSONInput(*fromFile, "routes")
				if err != nil {
					return err
				}
			} else {
				if fs.NArg() < 1 {
					return errors.New("usage: tsadm device routes set [--from-file=file] <device-id> [route...]")
				}
				routes = fs.Args()[1:]
			}
			if err := api.client.Devices().SetSubnetRoutes(ctx, fs.Arg(0), routes); err != nil {
				return err
			}
			return writeOK(stdout)
		default:
			return fmt.Errorf("unknown device routes command %q", args[1])
		}
	case "attrs":
		return runDeviceAttrs(ctx, api, args[1:], stdout)
	case "invite", "invites":
		return runDeviceInviteSubcommand(ctx, api, args, stdout)
	default:
		return fmt.Errorf("unknown device command %q", args[0])
	}
}

func runDeviceAttrs(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm device attrs get|set|delete|patch")
	}
	switch args[0] {
	case "get":
		jsonOut, rest, err := parseJSONLeaf("device attrs get", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: tsadm device attrs get [--json] <device-id>")
		}
		attrs, err := api.client.Devices().GetPostureAttributes(ctx, rest[0])
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, attrs)
		}
		return writeDevicePostureAttrs(stdout, attrs)
	case "set":
		fs := newLeafFlagSet("device attrs set")
		expiry := fs.String("expiry", "", "RFC3339 expiry timestamp")
		comment := fs.String("comment", "", "attribute comment")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 3 {
			return errors.New("usage: tsadm device attrs set [--expiry=time] [--comment=text] <device-id> <attribute> <value>")
		}
		value, err := parseJSONValue(fs.Arg(2))
		if err != nil {
			return err
		}
		body, err := deviceAttrRequestBody(value, *expiry, *comment)
		if err != nil {
			return err
		}
		if err := api.doJSON(ctx, http.MethodPost, []string{"device", fs.Arg(0), "attributes", fs.Arg(1)}, body, nil); err != nil {
			return err
		}
		return writeOK(stdout)
	case "delete":
		if len(args) != 3 {
			return errors.New("usage: tsadm device attrs delete <device-id> <attribute>")
		}
		if err := api.client.Devices().DeletePostureAttribute(ctx, args[1], args[2]); err != nil {
			return err
		}
		return writeOK(stdout)
	case "patch":
		fs := newLeafFlagSet("device attrs patch")
		fromFile := fs.String("from-file", "", "read attribute patch JSON from path")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 || *fromFile == "" {
			return errors.New("usage: tsadm device attrs patch --from-file=file <device-id>")
		}
		attrs, err := readDeviceAttrPatchInput(*fromFile)
		if err != nil {
			return err
		}
		for _, key := range sortedMapKeys(attrs) {
			if err := api.doJSON(ctx, http.MethodPost, []string{"device", fs.Arg(0), "attributes", key}, attrs[key], nil); err != nil {
				return err
			}
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown device attrs command %q", args[0])
	}
}

func parseJSONValue(s string) (any, error) {
	var v any
	if err := json.Unmarshal([]byte(s), &v); err == nil {
		return v, nil
	}
	return s, nil
}

func deviceAttrRequestBody(value any, expiry, comment string) (map[string]any, error) {
	body := map[string]any{"value": value}
	if expiry != "" {
		if _, err := time.Parse(time.RFC3339, expiry); err != nil {
			return nil, fmt.Errorf("invalid expiry: %w", err)
		}
		body["expiry"] = expiry
	}
	if comment != "" {
		body["comment"] = comment
	}
	return body, nil
}

func readDeviceAttrPatchInput(path string) (map[string]map[string]any, error) {
	body, err := readInputFile(path)
	if err != nil {
		return nil, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	attrs := make(map[string]map[string]any, len(raw))
	for key, msg := range raw {
		var obj map[string]any
		if err := json.Unmarshal(msg, &obj); err == nil && hasDeviceAttrRequestKeys(obj) {
			if _, ok := obj["value"]; !ok {
				return nil, fmt.Errorf("attribute %q missing value", key)
			}
			if expiry, ok := obj["expiry"].(string); ok && expiry != "" {
				if _, err := time.Parse(time.RFC3339, expiry); err != nil {
					return nil, fmt.Errorf("attribute %q invalid expiry: %w", key, err)
				}
			}
			attrs[key] = obj
			continue
		}
		var value any
		if err := json.Unmarshal(msg, &value); err != nil {
			return nil, err
		}
		attrs[key] = map[string]any{"value": value}
	}
	return attrs, nil
}

func hasDeviceAttrRequestKeys(m map[string]any) bool {
	for _, key := range []string{"value", "expiry", "comment"} {
		if _, ok := m[key]; ok {
			return true
		}
	}
	return false
}

func writeDeviceList(w io.Writer, devices []tsclient.Device) error {
	rows := make([][]string, 0, len(devices))
	for _, d := range devices {
		addr := "-"
		if len(d.Addresses) > 0 && d.Addresses[0] != "" {
			addr = d.Addresses[0]
		}
		rows = append(rows, []string{
			addr,
			firstNonEmpty(d.Name, d.Hostname, d.NodeID, d.ID),
			d.User,
			d.OS,
			onlineStatus(d.ConnectedToControl),
			d.NodeID,
		})
	}
	return writeTable(w, []string{"ADDR", "NAME", "USER", "OS", "STATUS", "NODE ID"}, rows)
}

func writeDevice(w io.Writer, d *tsclient.Device) error {
	if d == nil {
		return writeKV(w, nil)
	}
	lastSeen := "-"
	if d.LastSeen != nil {
		lastSeen = formatTime(d.LastSeen.Time)
	}
	return writeKV(w, [][2]string{
		{"Name", d.Name},
		{"Hostname", d.Hostname},
		{"Node ID", d.NodeID},
		{"ID", d.ID},
		{"Addresses", join(d.Addresses)},
		{"User", d.User},
		{"OS", d.OS},
		{"Status", onlineStatus(d.ConnectedToControl)},
		{"Authorized", yesNo(d.Authorized)},
		{"Ephemeral", yesNo(d.IsEphemeral)},
		{"External", yesNo(d.IsExternal)},
		{"Tags", join(d.Tags)},
		{"Client", d.ClientVersion},
		{"Created", formatTime(d.Created.Time)},
		{"Expires", formatTime(d.Expires.Time)},
		{"Last Seen", lastSeen},
	})
}

func writeDeviceRoutes(w io.Writer, routes *tsclient.DeviceRoutes) error {
	if routes == nil {
		return writeTable(w, []string{"ROUTE", "STATE"}, nil)
	}
	rows := make([][]string, 0, len(routes.Advertised)+len(routes.Enabled))
	seen := map[string]bool{}
	for _, route := range routes.Enabled {
		rows = append(rows, []string{route, "enabled"})
		seen[route] = true
	}
	for _, route := range routes.Advertised {
		if seen[route] {
			continue
		}
		rows = append(rows, []string{route, "advertised"})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i][0] < rows[j][0] })
	return writeTable(w, []string{"ROUTE", "STATE"}, rows)
}

func writeDevicePostureAttrs(w io.Writer, attrs *tsclient.DevicePostureAttributes) error {
	if attrs == nil {
		return writeTable(w, []string{"ATTRIBUTE", "VALUE", "EXPIRES"}, nil)
	}
	rows := make([][]string, 0, len(attrs.Attributes))
	for _, key := range sortedMapKeys(attrs.Attributes) {
		expires := "-"
		if expiry, ok := attrs.Expiries[key]; ok {
			expires = formatTime(expiry.Time)
		}
		rows = append(rows, []string{key, fmt.Sprint(attrs.Attributes[key]), expires})
	}
	if len(rows) == 0 && len(attrs.Expiries) > 0 {
		for _, key := range sortedMapKeys(attrs.Expiries) {
			rows = append(rows, []string{key, "", formatTime(attrs.Expiries[key].Time)})
		}
	}
	return writeTable(w, []string{"ATTRIBUTE", "VALUE", "EXPIRES"}, rows)
}
