package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runPosture(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] != "integrations" {
		return errors.New("usage: tsadm posture integrations list|get")
	}
	if len(args) < 2 {
		return errors.New("usage: tsadm posture integrations list|get")
	}
	switch args[1] {
	case "list":
		jsonOut, rest, err := parseJSONLeaf("posture integrations list", args[2:])
		if err != nil {
			return err
		}
		if len(rest) != 0 {
			return errors.New("usage: tsadm posture integrations list [--json]")
		}
		integrations, err := api.client.DevicePosture().ListIntegrations(ctx)
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, integrations)
		}
		return writePostureIntegrationList(stdout, integrations)
	case "get":
		jsonOut, rest, err := parseJSONLeaf("posture integrations get", args[2:])
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: tsadm posture integrations get [--json] <integration-id>")
		}
		integration, err := api.client.DevicePosture().GetIntegration(ctx, rest[0])
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, integration)
		}
		return writePostureIntegration(stdout, integration)
	default:
		return fmt.Errorf("unknown posture integrations command %q", args[1])
	}
}

func writePostureIntegrationList(w io.Writer, integrations []tsclient.PostureIntegration) error {
	rows := make([][]string, 0, len(integrations))
	for _, integration := range integrations {
		rows = append(rows, []string{integration.ID, string(integration.Provider), integration.CloudID, integration.ClientID, integration.TenantID})
	}
	return writeTable(w, []string{"ID", "PROVIDER", "CLOUD", "CLIENT", "TENANT"}, rows)
}

func writePostureIntegration(w io.Writer, integration *tsclient.PostureIntegration) error {
	if integration == nil {
		return writeKV(w, nil)
	}
	return writeKV(w, [][2]string{
		{"ID", integration.ID},
		{"Provider", string(integration.Provider)},
		{"Cloud", integration.CloudID},
		{"Client", integration.ClientID},
		{"Tenant", integration.TenantID},
	})
}
