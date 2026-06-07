package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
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
		if api.json {
			return writeJSON(stdout, webhooks)
		}
		return writeWebhookList(stdout, webhooks)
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
		if api.json {
			return writeJSON(stdout, webhook)
		}
		return writeWebhook(stdout, webhook)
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
		if api.json {
			return writeJSON(stdout, webhook)
		}
		return writeWebhook(stdout, webhook)
	default:
		return fmt.Errorf("unknown webhook command %q", args[0])
	}
}

func writeWebhookList(w io.Writer, webhooks []tsclient.Webhook) error {
	rows := make([][]string, 0, len(webhooks))
	for _, wh := range webhooks {
		rows = append(rows, []string{
			wh.EndpointID,
			wh.EndpointURL,
			string(wh.ProviderType),
			joinWebhookSubscriptions(wh.Subscriptions),
		})
	}
	return writeTable(w, []string{"ID", "URL", "PROVIDER", "SUBSCRIPTIONS"}, rows)
}

func writeWebhook(w io.Writer, wh *tsclient.Webhook) error {
	if wh == nil {
		return writeKV(w, nil)
	}
	secret := ""
	if wh.Secret != nil {
		secret = *wh.Secret
	}
	return writeKV(w, [][2]string{
		{"ID", wh.EndpointID},
		{"URL", wh.EndpointURL},
		{"Provider", string(wh.ProviderType)},
		{"Creator", wh.CreatorLoginName},
		{"Created", formatTime(wh.Created)},
		{"Modified", formatTime(wh.LastModified)},
		{"Subscriptions", joinWebhookSubscriptions(wh.Subscriptions)},
		{"Secret", secret},
	})
}

func joinWebhookSubscriptions(subs []tsclient.WebhookSubscriptionType) string {
	vals := make([]string, 0, len(subs))
	for _, sub := range subs {
		vals = append(vals, string(sub))
	}
	return join(vals)
}
