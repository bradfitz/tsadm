package main

import (
	"context"
	"errors"
	"fmt"
	"io"
)

func runWebhooks(ctx context.Context, api *apiClient, noun string, args []string, stdout io.Writer) error {
	if noun == "webhooks" {
		if len(args) != 1 || args[0] != "list" {
			return errors.New("usage: tsadm webhooks list")
		}
		webhooks, err := api.client.Webhooks().List(ctx)
		if err != nil {
			return err
		}
		return writeJSON(stdout, webhooks)
	}
	if len(args) < 2 {
		return errors.New("usage: tsadm webhook get|test|rotate-secret <endpoint-id>")
	}
	switch args[0] {
	case "get":
		if len(args) != 2 {
			return errors.New("usage: tsadm webhook get <endpoint-id>")
		}
		webhook, err := api.client.Webhooks().Get(ctx, args[1])
		if err != nil {
			return err
		}
		return writeJSON(stdout, webhook)
	case "test":
		if len(args) != 2 {
			return errors.New("usage: tsadm webhook test <endpoint-id>")
		}
		if err := api.client.Webhooks().Test(ctx, args[1]); err != nil {
			return err
		}
		return writeOK(stdout)
	case "rotate-secret":
		if len(args) != 2 {
			return errors.New("usage: tsadm webhook rotate-secret <endpoint-id>")
		}
		webhook, err := api.client.Webhooks().RotateSecret(ctx, args[1])
		if err != nil {
			return err
		}
		return writeJSON(stdout, webhook)
	default:
		return fmt.Errorf("unknown webhook command %q", args[0])
	}
}
