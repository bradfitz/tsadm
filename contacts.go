package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runContacts(ctx context.Context, api *apiClient, noun string, args []string, stdout io.Writer) error {
	switch {
	case len(args) >= 1 && args[0] == "get":
		jsonOut, rest, err := parseJSONLeaf("contact get", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 0 {
			return errors.New("usage: tsadm contact get [--json]")
		}
		contacts, err := api.client.Contacts().Get(ctx)
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, contacts)
		}
		return writeContacts(stdout, contacts)
	default:
		return fmt.Errorf("usage: tsadm %s get", noun)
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
