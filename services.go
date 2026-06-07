package main

import (
	"context"
	"errors"
	"fmt"
	"io"
)

func runServices(ctx context.Context, api *apiClient, noun string, args []string, stdout io.Writer) error {
	if noun == "services" {
		if len(args) != 1 || args[0] != "list" {
			return errors.New("usage: tsadm services list")
		}
		services, err := api.client.Services().List(ctx)
		if err != nil {
			return err
		}
		return writeJSON(stdout, services)
	}
	if len(args) != 2 || args[0] != "get" {
		return errors.New("usage: tsadm service get <service-name>")
	}
	service, err := api.client.Services().Get(ctx, args[1])
	if err != nil {
		return err
	}
	if service == nil {
		return fmt.Errorf("service %q not found", args[1])
	}
	return writeJSON(stdout, service)
}
