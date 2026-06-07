package main

import (
	"context"
	"errors"
	"fmt"
	"io"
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
		return writeJSON(stdout, contacts)
	case "contact":
		return errors.New("usage: tsadm contacts get")
	default:
		return fmt.Errorf("unknown contacts command %q", noun)
	}
}
