package main

import (
	"context"
	"errors"
	"fmt"
	"io"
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
		if len(args) != 2 {
			return errors.New("usage: tsadm posture integrations list")
		}
		integrations, err := api.client.DevicePosture().ListIntegrations(ctx)
		if err != nil {
			return err
		}
		return writeJSON(stdout, integrations)
	case "get":
		if len(args) != 3 {
			return errors.New("usage: tsadm posture integrations get <integration-id>")
		}
		integration, err := api.client.DevicePosture().GetIntegration(ctx, args[2])
		if err != nil {
			return err
		}
		return writeJSON(stdout, integration)
	default:
		return fmt.Errorf("unknown posture integrations command %q", args[1])
	}
}
