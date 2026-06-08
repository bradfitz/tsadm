package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runSettings(ctx context.Context, api *apiClient, noun string, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: tsadm %s get|patch", noun)
	}
	switch args[0] {
	case "get":
		jsonOut, rest, err := parseJSONLeaf(noun+" get", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 0 {
			return fmt.Errorf("usage: tsadm %s get [--json]", noun)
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
		fs := newLeafFlagSet(noun + " patch")
		fromFile := fs.String("from-file", "", "read UpdateTailnetSettingsRequest JSON from path")
		aclsExternallyManagedOn := fs.Bool("acls-externally-managed-on", false, "enable or disable externally managed ACLs")
		aclsExternalLink := fs.String("acls-external-link", "", "external ACL management URL")
		devicesApprovalOn := fs.Bool("devices-approval-on", false, "enable or disable device approval")
		devicesAutoUpdatesOn := fs.Bool("devices-auto-updates-on", false, "enable or disable device auto updates")
		devicesKeyDurationDays := fs.Int("devices-key-duration-days", 0, "device key duration in days")
		usersApprovalOn := fs.Bool("users-approval-on", false, "enable or disable user approval")
		externalTailnetsAllowedFor := fs.String("external-tailnets-allowed-for", "", "who can join external tailnets: none, admin, or member")
		networkFlowLoggingOn := fs.Bool("network-flow-logging-on", false, "enable or disable network flow logging")
		regionalRoutingOn := fs.Bool("regional-routing-on", false, "enable or disable regional routing")
		postureIdentityCollectionOn := fs.Bool("posture-identity-collection-on", false, "enable or disable posture identity collection")
		httpsEnabled := fs.Bool("https-enabled", false, "enable or disable HTTPS")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return fmt.Errorf("usage: tsadm %s patch [setting flags] | --from-file=file", noun)
		}
		var req tsclient.UpdateTailnetSettingsRequest
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			set[f.Name] = true
		})
		if *fromFile != "" {
			if len(set) != 1 {
				return fmt.Errorf("usage: tsadm %s patch [setting flags] | --from-file=file", noun)
			}
			if err := readJSONInput(*fromFile, &req); err != nil {
				return err
			}
		} else {
			if len(set) == 0 {
				return fmt.Errorf("usage: tsadm %s patch [setting flags] | --from-file=file", noun)
			}
			if set["acls-externally-managed-on"] {
				req.ACLsExternallyManagedOn = aclsExternallyManagedOn
			}
			if set["acls-external-link"] {
				req.ACLsExternalLink = aclsExternalLink
			}
			if set["devices-approval-on"] {
				req.DevicesApprovalOn = devicesApprovalOn
			}
			if set["devices-auto-updates-on"] {
				req.DevicesAutoUpdatesOn = devicesAutoUpdatesOn
			}
			if set["devices-key-duration-days"] {
				req.DevicesKeyDurationDays = devicesKeyDurationDays
			}
			if set["users-approval-on"] {
				req.UsersApprovalOn = usersApprovalOn
			}
			if set["external-tailnets-allowed-for"] {
				role, err := parseRoleAllowedToJoinExternalTailnets(*externalTailnetsAllowedFor)
				if err != nil {
					return err
				}
				req.UsersRoleAllowedToJoinExternalTailnets = &role
			}
			if set["network-flow-logging-on"] {
				req.NetworkFlowLoggingOn = networkFlowLoggingOn
			}
			if set["regional-routing-on"] {
				req.RegionalRoutingOn = regionalRoutingOn
			}
			if set["posture-identity-collection-on"] {
				req.PostureIdentityCollectionOn = postureIdentityCollectionOn
			}
			if set["https-enabled"] {
				req.HTTPSEnabled = httpsEnabled
			}
		}
		if err := api.client.TailnetSettings().Update(ctx, req); err != nil {
			return err
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown settings command %q", args[0])
	}
}

func parseRoleAllowedToJoinExternalTailnets(s string) (tsclient.RoleAllowedToJoinExternalTailnets, error) {
	switch s {
	case string(tsclient.RoleAllowedToJoinExternalTailnetsNone):
		return tsclient.RoleAllowedToJoinExternalTailnetsNone, nil
	case string(tsclient.RoleAllowedToJoinExternalTailnetsAdmin):
		return tsclient.RoleAllowedToJoinExternalTailnetsAdmin, nil
	case string(tsclient.RoleAllowedToJoinExternalTailnetsMember):
		return tsclient.RoleAllowedToJoinExternalTailnetsMember, nil
	default:
		return "", fmt.Errorf("unknown external-tailnets-allowed-for value %q", s)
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
