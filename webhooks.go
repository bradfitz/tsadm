package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runWebhooks(ctx context.Context, api *apiClient, noun string, args []string, stdout io.Writer) error {
	if len(args) >= 1 && args[0] == "list" {
		jsonOut, rest, err := parseJSONLeaf("webhook list", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 0 {
			return errors.New("usage: tsadm webhook list [--json]")
		}
		webhooks, err := api.client.Webhooks().List(ctx)
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, webhooks)
		}
		return writeWebhookList(stdout, webhooks)
	}
	if len(args) == 0 {
		return fmt.Errorf("usage: tsadm %s list|create|get|patch|delete|test|rotate-secret", noun)
	}
	switch args[0] {
	case "create":
		jsonOut, rest, err := parseWebhookCreateFlags(args[1:])
		if err != nil {
			return err
		}
		webhook, err := api.client.Webhooks().Create(ctx, rest)
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, webhook)
		}
		return writeWebhook(stdout, webhook)
	case "get":
		jsonOut, rest, err := parseJSONLeaf("webhook get", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: tsadm webhook get [--json] <endpoint-id>")
		}
		webhook, err := api.client.Webhooks().Get(ctx, rest[0])
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, webhook)
		}
		return writeWebhook(stdout, webhook)
	case "patch":
		jsonOut, endpointID, subscriptions, err := parseWebhookPatchFlags(args[1:])
		if err != nil {
			return err
		}
		webhook, err := api.client.Webhooks().Update(ctx, endpointID, subscriptions)
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, webhook)
		}
		return writeWebhook(stdout, webhook)
	case "delete":
		if len(args) != 2 {
			return errors.New("usage: tsadm webhook delete <endpoint-id>")
		}
		if err := api.client.Webhooks().Delete(ctx, args[1]); err != nil {
			return err
		}
		return writeOK(stdout)
	case "test":
		if len(args) != 2 {
			return errors.New("usage: tsadm webhook test <endpoint-id>")
		}
		if err := api.client.Webhooks().Test(ctx, args[1]); err != nil {
			return err
		}
		return writeOK(stdout)
	case "rotate-secret":
		jsonOut, rest, err := parseJSONLeaf("webhook rotate-secret", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: tsadm webhook rotate-secret [--json] <endpoint-id>")
		}
		webhook, err := api.client.Webhooks().RotateSecret(ctx, rest[0])
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, webhook)
		}
		return writeWebhook(stdout, webhook)
	default:
		return fmt.Errorf("unknown webhook command %q", args[0])
	}
}

func parseWebhookCreateFlags(args []string) (bool, tsclient.CreateWebhookRequest, error) {
	fs := newLeafFlagSet("webhook create")
	jsonOut := fs.Bool("json", false, "emit JSON")
	endpointURL := fs.String("url", "", "webhook endpoint URL")
	provider := fs.String("provider", "", "provider type")
	fromFile := fs.String("from-file", "", "read CreateWebhookRequest JSON from path")
	var subscriptions webhookSubscriptionFlag
	fs.Var(&subscriptions, "subscription", "webhook subscription type; may be repeated")
	if err := fs.Parse(args); err != nil {
		return false, tsclient.CreateWebhookRequest{}, err
	}
	if fs.NArg() != 0 {
		return false, tsclient.CreateWebhookRequest{}, errors.New("usage: tsadm webhook create [--json] (--url=url --subscription=type... [--provider=provider] | --from-file=file)")
	}
	if *fromFile != "" {
		if *endpointURL != "" || *provider != "" || len(subscriptions) != 0 {
			return false, tsclient.CreateWebhookRequest{}, errors.New("usage: tsadm webhook create [--json] (--url=url --subscription=type... [--provider=provider] | --from-file=file)")
		}
		var req tsclient.CreateWebhookRequest
		if err := readJSONInput(*fromFile, &req); err != nil {
			return false, tsclient.CreateWebhookRequest{}, err
		}
		return *jsonOut, req, nil
	}
	if *endpointURL == "" || len(subscriptions) == 0 {
		return false, tsclient.CreateWebhookRequest{}, errors.New("usage: tsadm webhook create [--json] (--url=url --subscription=type... [--provider=provider] | --from-file=file)")
	}
	req := tsclient.CreateWebhookRequest{
		EndpointURL:   *endpointURL,
		ProviderType:  tsclient.WebhookProviderType(*provider),
		Subscriptions: subscriptions,
	}
	return *jsonOut, req, nil
}

func parseWebhookPatchFlags(args []string) (bool, string, []tsclient.WebhookSubscriptionType, error) {
	fs := newLeafFlagSet("webhook patch")
	jsonOut := fs.Bool("json", false, "emit JSON")
	fromFile := fs.String("from-file", "", "read webhook patch JSON from path")
	var subscriptions webhookSubscriptionFlag
	fs.Var(&subscriptions, "subscription", "webhook subscription type; may be repeated")
	if err := fs.Parse(args); err != nil {
		return false, "", nil, err
	}
	if fs.NArg() != 1 {
		return false, "", nil, errors.New("usage: tsadm webhook patch [--json] (--subscription=type... | --from-file=file) <endpoint-id>")
	}
	if *fromFile != "" {
		if len(subscriptions) != 0 {
			return false, "", nil, errors.New("usage: tsadm webhook patch [--json] (--subscription=type... | --from-file=file) <endpoint-id>")
		}
		var req struct {
			Subscriptions []tsclient.WebhookSubscriptionType `json:"subscriptions"`
		}
		if err := readJSONInput(*fromFile, &req); err != nil {
			return false, "", nil, err
		}
		if len(req.Subscriptions) == 0 {
			return false, "", nil, errors.New("webhook patch requires at least one subscription")
		}
		return *jsonOut, fs.Arg(0), req.Subscriptions, nil
	}
	if len(subscriptions) == 0 {
		return false, "", nil, errors.New("usage: tsadm webhook patch [--json] (--subscription=type... | --from-file=file) <endpoint-id>")
	}
	return *jsonOut, fs.Arg(0), subscriptions, nil
}

type webhookSubscriptionFlag []tsclient.WebhookSubscriptionType

func (f *webhookSubscriptionFlag) String() string {
	vals := make([]string, 0, len(*f))
	for _, v := range *f {
		vals = append(vals, string(v))
	}
	return strings.Join(vals, ",")
}

func (f *webhookSubscriptionFlag) Set(s string) error {
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		*f = append(*f, tsclient.WebhookSubscriptionType(part))
	}
	return nil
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
