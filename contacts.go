package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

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
	case len(args) >= 1 && args[0] == "set":
		fs := newLeafFlagSet("contact set")
		email := fs.String("email", "", "contact email address")
		fromFile := fs.String("from-file", "", "read UpdateContactRequest JSON from path")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 || (*email == "") == (*fromFile == "") {
			return errors.New("usage: tsadm contact set (--email=email | --from-file=file) account|support|security")
		}
		contactType, err := parseContactType(fs.Arg(0))
		if err != nil {
			return err
		}
		var req tsclient.UpdateContactRequest
		if *fromFile != "" {
			if err := readJSONInput(*fromFile, &req); err != nil {
				return err
			}
		} else {
			req.Email = email
		}
		if err := api.client.Contacts().Update(ctx, contactType, req); err != nil {
			return err
		}
		return writeOK(stdout)
	case len(args) >= 1 && args[0] == "resend-verification":
		if len(args) != 2 {
			return errors.New("usage: tsadm contact resend-verification account|support|security")
		}
		contactType, err := parseContactType(args[1])
		if err != nil {
			return err
		}
		if err := api.doJSON(ctx, http.MethodPost, []string{"tailnet", api.cfg.tailnet, "contacts", string(contactType), "resend-verification-email"}, nil, nil); err != nil {
			return err
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("usage: tsadm %s get|set|resend-verification", noun)
	}
}

func parseContactType(s string) (tsclient.ContactType, error) {
	switch s {
	case string(tsclient.ContactAccount):
		return tsclient.ContactAccount, nil
	case string(tsclient.ContactSupport):
		return tsclient.ContactSupport, nil
	case string(tsclient.ContactSecurity):
		return tsclient.ContactSecurity, nil
	default:
		return "", fmt.Errorf("unknown contact type %q", s)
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
