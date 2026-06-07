package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	tsclient "tailscale.com/client/tailscale/v2"
)

func runUsers(ctx context.Context, api *apiClient, noun string, args []string, stdout io.Writer) error {
	if len(args) >= 1 && args[0] == "list" {
		jsonOut, rest, err := parseJSONLeaf("user list", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 0 {
			return errors.New("usage: tsadm user list [--json]")
		}
		users, err := api.client.Users().List(ctx, nil, nil)
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, users)
		}
		return writeUserList(stdout, users)
	}
	if len(args) == 0 {
		return errors.New("usage: tsadm user list|get|role|approve|suspend|restore|delete")
	}
	if noun == "users" {
		return errors.New("usage: tsadm user list")
	}
	switch args[0] {
	case "get":
		jsonOut, rest, err := parseJSONLeaf("user get", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: tsadm user get [--json] <user-id>")
		}
		user, err := api.client.Users().Get(ctx, rest[0])
		if err != nil {
			return err
		}
		if user == nil {
			return fmt.Errorf("user %q not found", rest[0])
		}
		if jsonOut {
			return writeJSON(stdout, user)
		}
		return writeUser(stdout, user)
	case "role":
		if len(args) != 4 || args[1] != "set" {
			return errors.New("usage: tsadm user role set <user-id> <role>")
		}
		if err := api.doJSON(ctx, http.MethodPost, []string{"users", args[2], "role"}, map[string]string{"role": args[3]}, nil); err != nil {
			return err
		}
		return writeOK(stdout)
	case "approve", "suspend", "restore", "delete":
		if len(args) != 2 {
			return fmt.Errorf("usage: tsadm user %s <user-id>", args[0])
		}
		if err := api.doJSON(ctx, http.MethodPost, []string{"users", args[1], args[0]}, nil, nil); err != nil {
			return err
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown user command %q", args[0])
	}
}

func writeUserList(w io.Writer, users []tsclient.User) error {
	rows := make([][]string, 0, len(users))
	for _, u := range users {
		rows = append(rows, []string{
			u.ID,
			u.LoginName,
			u.DisplayName,
			string(u.Role),
			string(u.Status),
			fmt.Sprint(u.DeviceCount),
			yesNo(u.CurrentlyConnected),
		})
	}
	return writeTable(w, []string{"ID", "LOGIN", "NAME", "ROLE", "STATUS", "DEVICES", "ONLINE"}, rows)
}

func writeUser(w io.Writer, u *tsclient.User) error {
	if u == nil {
		return writeKV(w, nil)
	}
	return writeKV(w, [][2]string{
		{"ID", u.ID},
		{"Login", u.LoginName},
		{"Name", u.DisplayName},
		{"Role", string(u.Role)},
		{"Status", string(u.Status)},
		{"Type", string(u.Type)},
		{"Tailnet", u.TailnetID},
		{"Devices", fmt.Sprint(u.DeviceCount)},
		{"Online", yesNo(u.CurrentlyConnected)},
		{"Created", formatTime(u.Created)},
		{"Last Seen", formatTime(u.LastSeen)},
	})
}
