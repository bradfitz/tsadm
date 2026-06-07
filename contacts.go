package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runContacts(ctx context.Context, api *apiClient, noun string, args []string, stdout io.Writer) error {
	switch noun {
	case "contacts":
		if len(args) != 1 || args[0] != "get" {
			return errors.New("usage: tsadm contacts get")
		}
		contacts, err := api.client.Contacts().Get(ctx)
		if err != nil {
			return err
		}
		if api.json {
			return writeJSON(stdout, contacts)
		}
		return writeContacts(stdout, contacts)
	case "contact":
		return errors.New("usage: tsadm contacts get")
	default:
		return fmt.Errorf("unknown contacts command %q", noun)
	}
}

func writeContacts(w io.Writer, contacts *tsclient.Contacts) error {
	if contacts == nil {
		return writeTable(w, []string{"TYPE", "EMAIL", "FALLBACK", "NEEDS VERIFICATION"}, nil)
	}
	rows := [][]string{
		{"account", contacts.Account.Email, contacts.Account.FallbackEmail, yesNo(contacts.Account.NeedsVerification)},
		{"support", contacts.Support.Email, contacts.Support.FallbackEmail, yesNo(contacts.Support.NeedsVerification)},
		{"security", contacts.Security.Email, contacts.Security.FallbackEmail, yesNo(contacts.Security.NeedsVerification)},
	}
	return writeTable(w, []string{"TYPE", "EMAIL", "FALLBACK", "NEEDS VERIFICATION"}, rows)
}
