package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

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
