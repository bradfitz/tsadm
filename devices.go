package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

func runDevice(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) != 2 || args[0] != "get" {
		return errors.New("usage: tsadm device get <device-id>")
	}
	dev, err := api.client.Devices().Get(ctx, args[1])
	if err != nil {
		return err
	}
	body, err := json.MarshalIndent(dev, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	_, err = stdout.Write(body)
	return err
}

func unknownDeviceCommand(cmd string) error {
	return fmt.Errorf("unknown device command %q", cmd)
}
