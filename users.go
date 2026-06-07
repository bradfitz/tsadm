package main

import (
	"context"
	"errors"
	"fmt"
	"io"
)

func runUsers(ctx context.Context, api *apiClient, noun string, args []string, stdout io.Writer) error {
	if noun == "users" {
		if len(args) != 1 || args[0] != "list" {
			return errors.New("usage: tsadm users list")
		}
		users, err := api.client.Users().List(ctx, nil, nil)
		if err != nil {
			return err
		}
		return writeJSON(stdout, users)
	}
	if len(args) != 2 || args[0] != "get" {
		return errors.New("usage: tsadm user get <user-id>")
	}
	user, err := api.client.Users().Get(ctx, args[1])
	if err != nil {
		return err
	}
	if user == nil {
		return fmt.Errorf("user %q not found", args[1])
	}
	return writeJSON(stdout, user)
}
