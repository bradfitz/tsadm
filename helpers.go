package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

func newLeafFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func parseJSONLeaf(name string, args []string) (bool, []string, error) {
	fs := newLeafFlagSet(name)
	jsonOut := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return false, nil, err
	}
	return *jsonOut, fs.Args(), nil
}

func writeJSON(w io.Writer, v any) error {
	body, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	_, err = w.Write(body)
	return err
}

func writeOK(w io.Writer) error {
	_, err := fmt.Fprintln(w, "ok")
	return err
}

func writeTable(w io.Writer, headers []string, rows [][]string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(headers, "\t"))
	for _, row := range rows {
		fmt.Fprintln(tw, strings.Join(row, "\t"))
	}
	return tw.Flush()
}

func writeKV(w io.Writer, rows [][2]string) error {
	tableRows := make([][]string, 0, len(rows))
	for _, row := range rows {
		if row[1] == "" {
			continue
		}
		tableRows = append(tableRows, []string{row[0], row[1]})
	}
	return writeTable(w, []string{"FIELD", "VALUE"}, tableRows)
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

func onlineStatus(v bool) string {
	if v {
		return "online"
	}
	return "offline"
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func join(vals []string) string {
	if len(vals) == 0 {
		return "-"
	}
	return strings.Join(vals, ",")
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format("2006-01-02")
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func readInputFile(path string) ([]byte, error) {
	if path == "" || path == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(path)
}

func readJSONInput(path string, dst any) error {
	body, err := readInputFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, dst)
}

func readStringSliceJSONInput(path, key string) ([]string, error) {
	body, err := readInputFile(path)
	if err != nil {
		return nil, err
	}
	var vals []string
	if err := json.Unmarshal(body, &vals); err == nil {
		return vals, nil
	}
	var obj map[string][]string
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	return obj[key], nil
}
