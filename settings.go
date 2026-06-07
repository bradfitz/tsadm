package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runSettings(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm settings get|patch")
	}
	switch args[0] {
	case "get":
		jsonOut, rest, err := parseJSONLeaf("settings get", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 0 {
			return errors.New("usage: tsadm settings get [--json]")
		}
		settings, err := api.client.TailnetSettings().Get(ctx)
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, settings)
		}
		return writeSettings(stdout, settings)
	case "patch":
		fs := newLeafFlagSet("settings patch")
		fromFile := fs.String("from-file", "", "read UpdateTailnetSettingsRequest JSON from path")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 || *fromFile == "" {
			return errors.New("usage: tsadm settings patch --from-file=file")
		}
		var req tsclient.UpdateTailnetSettingsRequest
		if err := readJSONInput(*fromFile, &req); err != nil {
			return err
		}
		if err := api.client.TailnetSettings().Update(ctx, req); err != nil {
			return err
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown settings command %q", args[0])
	}
}

func writeSettings(w io.Writer, s *tsclient.TailnetSettings) error {
	if s == nil {
		return writeKV(w, nil)
	}
	return writeKV(w, [][2]string{
		{"ACLs Externally Managed", yesNo(s.ACLsExternallyManagedOn)},
		{"ACLs External Link", s.ACLsExternalLink},
		{"Device Approval", yesNo(s.DevicesApprovalOn)},
		{"Device Auto Updates", yesNo(s.DevicesAutoUpdatesOn)},
		{"Device Key Duration Days", fmt.Sprint(s.DevicesKeyDurationDays)},
		{"User Approval", yesNo(s.UsersApprovalOn)},
		{"External Tailnets Allowed For", string(s.UsersRoleAllowedToJoinExternalTailnets)},
		{"Network Flow Logging", yesNo(s.NetworkFlowLoggingOn)},
		{"Regional Routing", yesNo(s.RegionalRoutingOn)},
		{"Posture Identity Collection", yesNo(s.PostureIdentityCollectionOn)},
		{"HTTPS", yesNo(s.HTTPSEnabled)},
	})
}
