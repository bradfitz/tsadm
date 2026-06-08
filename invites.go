package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

type userInvite struct {
	ID              string `json:"id"`
	Role            string `json:"role"`
	TailnetID       int64  `json:"tailnetId"`
	InviterID       int64  `json:"inviterId"`
	Email           string `json:"email"`
	LastEmailSentAt string `json:"lastEmailSentAt"`
	InviteURL       string `json:"inviteUrl"`
}

type deviceInvite struct {
	ID              string      `json:"id"`
	Created         string      `json:"created"`
	TailnetID       int64       `json:"tailnetId"`
	DeviceID        int64       `json:"deviceId"`
	SharerID        int64       `json:"sharerId"`
	MultiUse        bool        `json:"multiUse"`
	AllowExitNode   bool        `json:"allowExitNode"`
	Email           string      `json:"email"`
	LastEmailSentAt string      `json:"lastEmailSentAt"`
	InviteURL       string      `json:"inviteUrl"`
	Accepted        bool        `json:"accepted"`
	AcceptedBy      *inviteUser `json:"acceptedBy,omitempty"`
}

type inviteUser struct {
	ID            int64  `json:"id"`
	DisplayName   string `json:"displayName"`
	LoginName     string `json:"loginName"`
	ProfilePicURL string `json:"profilePicURL"`
}

func runUserInvites(ctx context.Context, api *apiClient, noun string, args []string, stdout io.Writer) error {
	if len(args) >= 1 && args[0] == "list" {
		jsonOut, rest, err := parseJSONLeaf("user-invite list", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 0 {
			return errors.New("usage: tsadm user-invite list [--json]")
		}
		var invites []userInvite
		if err := api.doJSON(ctx, http.MethodGet, []string{"tailnet", api.cfg.tailnet, "user-invites"}, nil, &invites); err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, invites)
		}
		return writeUserInviteList(stdout, invites)
	}
	if noun == "user-invites" {
		return errors.New("usage: tsadm user-invite list")
	}
	if len(args) == 0 {
		return errors.New("usage: tsadm user-invite create|get|resend|delete")
	}
	switch args[0] {
	case "create":
		fs := newLeafFlagSet("user-invite create")
		email := fs.String("email", "", "email address to invite")
		role := fs.String("role", "", "role for invited user")
		fromFile := fs.String("from-file", "", "read invite request JSON from path")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("usage: tsadm user-invite create [--email=email] [--role=role] [--from-file=file] [--json]")
		}
		body, err := inviteCreateBody(*fromFile, map[string]any{
			"email": *email,
			"role":  *role,
		})
		if err != nil {
			return err
		}
		var invites []userInvite
		if err := api.doJSON(ctx, http.MethodPost, []string{"tailnet", api.cfg.tailnet, "user-invites"}, body, &invites); err != nil {
			return err
		}
		if *jsonOut {
			return writeJSON(stdout, invites)
		}
		return writeUserInviteList(stdout, invites)
	case "get":
		jsonOut, rest, err := parseJSONLeaf("user-invite get", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: tsadm user-invite get [--json] <invite-id>")
		}
		var invite userInvite
		if err := api.doJSON(ctx, http.MethodGet, []string{"user-invites", rest[0]}, nil, &invite); err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, invite)
		}
		return writeUserInvite(stdout, invite)
	case "resend":
		if len(args) != 2 {
			return errors.New("usage: tsadm user-invite resend <invite-id>")
		}
		if err := api.doJSON(ctx, http.MethodPost, []string{"user-invites", args[1], "resend"}, nil, nil); err != nil {
			return err
		}
		return writeOK(stdout)
	case "delete":
		if len(args) != 2 {
			return errors.New("usage: tsadm user-invite delete <invite-id>")
		}
		if err := api.doJSON(ctx, http.MethodDelete, []string{"user-invites", args[1]}, nil, nil); err != nil {
			return err
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown user-invite command %q", args[0])
	}
}

func runDeviceInvites(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: tsadm device-invite get|resend|delete|accept")
	}
	switch args[0] {
	case "get":
		jsonOut, rest, err := parseJSONLeaf("device-invite get", args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: tsadm device-invite get [--json] <invite-id>")
		}
		var invite deviceInvite
		if err := api.doJSON(ctx, http.MethodGet, []string{"device-invites", rest[0]}, nil, &invite); err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, invite)
		}
		return writeDeviceInvite(stdout, invite)
	case "resend":
		if len(args) != 2 {
			return errors.New("usage: tsadm device-invite resend <invite-id>")
		}
		if err := api.doJSON(ctx, http.MethodPost, []string{"device-invites", args[1], "resend"}, nil, nil); err != nil {
			return err
		}
		return writeOK(stdout)
	case "delete":
		if len(args) != 2 {
			return errors.New("usage: tsadm device-invite delete <invite-id>")
		}
		if err := api.doJSON(ctx, http.MethodDelete, []string{"device-invites", args[1]}, nil, nil); err != nil {
			return err
		}
		return writeOK(stdout)
	case "accept":
		fs := newLeafFlagSet("device-invite accept")
		fromFile := fs.String("from-file", "", "read accept request JSON from path")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		var body any
		if *fromFile != "" {
			var raw json.RawMessage
			if err := readJSONInput(*fromFile, &raw); err != nil {
				return err
			}
			body = raw
		} else {
			if fs.NArg() != 1 {
				return errors.New("usage: tsadm device-invite accept [--from-file=file] [--json] <invite-url-or-code>")
			}
			body = []map[string]string{{"invite": fs.Arg(0)}}
		}
		var resp any
		if *jsonOut {
			resp = &map[string]any{}
		}
		if err := api.doJSON(ctx, http.MethodPost, []string{"device-invites", "-", "accept"}, body, resp); err != nil {
			return err
		}
		if *jsonOut {
			return writeJSON(stdout, resp)
		}
		return writeOK(stdout)
	default:
		return fmt.Errorf("unknown device-invite command %q", args[0])
	}
}

func runDeviceInviteSubcommand(ctx context.Context, api *apiClient, args []string, stdout io.Writer) error {
	if len(args) < 2 {
		return errors.New("usage: tsadm device invite|invites")
	}
	switch args[0] {
	case "invites":
		if args[1] != "list" {
			return errors.New("usage: tsadm device invites list [--json] <device-id>")
		}
		jsonOut, rest, err := parseJSONLeaf("device invites list", args[2:])
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: tsadm device invites list [--json] <device-id>")
		}
		var invites []deviceInvite
		if err := api.doJSON(ctx, http.MethodGet, []string{"device", rest[0], "device-invites"}, nil, &invites); err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(stdout, invites)
		}
		return writeDeviceInviteList(stdout, invites)
	case "invite":
		if args[1] != "create" {
			return errors.New("usage: tsadm device invite create <device-id> [--email=email] [--from-file=file]")
		}
		fs := newLeafFlagSet("device invite create")
		email := fs.String("email", "", "email address to invite")
		multiUse := fs.Bool("multi-use", false, "allow invite to be accepted more than once")
		allowExitNode := fs.Bool("allow-exit-node", false, "allow invited user to use device as an exit node")
		fromFile := fs.String("from-file", "", "read invite request JSON from path")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return errors.New("usage: tsadm device invite create [--email=email] [--multi-use] [--allow-exit-node] [--from-file=file] [--json] <device-id>")
		}
		body, err := inviteCreateBody(*fromFile, map[string]any{
			"email":         *email,
			"multiUse":      *multiUse,
			"allowExitNode": *allowExitNode,
		})
		if err != nil {
			return err
		}
		var invites []deviceInvite
		if err := api.doJSON(ctx, http.MethodPost, []string{"device", fs.Arg(0), "device-invites"}, body, &invites); err != nil {
			return err
		}
		if *jsonOut {
			return writeJSON(stdout, invites)
		}
		return writeDeviceInviteList(stdout, invites)
	default:
		return errors.New("usage: tsadm device invite|invites")
	}
}

func inviteCreateBody(fromFile string, vals map[string]any) (any, error) {
	if fromFile != "" {
		var raw json.RawMessage
		if err := readJSONInput(fromFile, &raw); err != nil {
			return nil, err
		}
		return raw, nil
	}
	req := map[string]any{}
	for k, v := range vals {
		switch x := v.(type) {
		case string:
			if x != "" {
				req[k] = x
			}
		case bool:
			if x {
				req[k] = x
			}
		}
	}
	return []map[string]any{req}, nil
}

func writeUserInviteList(w io.Writer, invites []userInvite) error {
	rows := make([][]string, 0, len(invites))
	for _, invite := range invites {
		rows = append(rows, []string{
			invite.ID,
			invite.Email,
			invite.Role,
			invite.InviteURL,
		})
	}
	return writeTable(w, []string{"ID", "EMAIL", "ROLE", "URL"}, rows)
}

func writeUserInvite(w io.Writer, invite userInvite) error {
	return writeKV(w, [][2]string{
		{"ID", invite.ID},
		{"Email", invite.Email},
		{"Role", invite.Role},
		{"Tailnet ID", fmt.Sprint(invite.TailnetID)},
		{"Inviter ID", fmt.Sprint(invite.InviterID)},
		{"Last Email Sent", invite.LastEmailSentAt},
		{"URL", invite.InviteURL},
	})
}

func writeDeviceInviteList(w io.Writer, invites []deviceInvite) error {
	rows := make([][]string, 0, len(invites))
	for _, invite := range invites {
		rows = append(rows, []string{
			invite.ID,
			fmt.Sprint(invite.DeviceID),
			invite.Email,
			yesNo(invite.MultiUse),
			yesNo(invite.AllowExitNode),
			yesNo(invite.Accepted),
			invite.InviteURL,
		})
	}
	return writeTable(w, []string{"ID", "DEVICE", "EMAIL", "MULTI-USE", "EXIT NODE", "ACCEPTED", "URL"}, rows)
}

func writeDeviceInvite(w io.Writer, invite deviceInvite) error {
	acceptedBy := ""
	if invite.AcceptedBy != nil {
		acceptedBy = invite.AcceptedBy.LoginName
	}
	return writeKV(w, [][2]string{
		{"ID", invite.ID},
		{"Device ID", fmt.Sprint(invite.DeviceID)},
		{"Email", invite.Email},
		{"Multi-use", yesNo(invite.MultiUse)},
		{"Allow Exit Node", yesNo(invite.AllowExitNode)},
		{"Accepted", yesNo(invite.Accepted)},
		{"Accepted By", acceptedBy},
		{"URL", invite.InviteURL},
	})
}
