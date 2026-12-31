package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"solomast/sdk/config"
)

func runConfig(ctx context.Context, args []string) error {
	if len(args) < 1 || args[0] != "pull" {
		return errors.New("usage: solomast config pull --out <new directory> [--bindings <private JSON file>]")
	}
	flags := flag.NewFlagSet("config pull", flag.ContinueOnError)
	dir := flags.String("out", "", "new directory for this snapshot")
	aliases := flags.String("bindings", "", "local JSON map of allowed reference values")
	if err := flags.Parse(subArgs(args)); err != nil {
		return err
	}
	if *dir == "" || flags.NArg() != 0 {
		return errors.New("provide a new output directory with --out")
	}
	endpoint := os.Getenv("SOLOMAST_CONFIG_URL")
	u, err := url.Parse(endpoint)
	if err != nil {
		return errors.New("invalid configuration endpoint")
	}
	cfg, err := readClientConnection()
	if err != nil {
		return err
	}
	client, err := config.NewWithTransport(endpoint, os.Getenv("SOLOMAST_CONFIG_TOKEN"), savedPanelTransport(u, cfg))
	if err != nil {
		return err
	}
	snapshot, err := client.Pull(ctx, "")
	if err != nil {
		return err
	}
	if err = writeConfig(*dir, *aliases, snapshot); err != nil {
		return errors.Join(err, client.Report(ctx, snapshot.Version, "failed"))
	}
	fmt.Printf("Wrote configuration %s to %s\n", snapshot.Version, *dir)
	return client.Report(ctx, snapshot.Version, "written")
}

var envKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func writeConfig(dir, aliases string, s config.Snapshot) error {
	var bindings map[string]string
	if aliases != "" {
		f, err := os.Open(aliases) //nolint:gosec // G304: Only the local operator supplies this path via --bindings.
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		data, err := io.ReadAll(io.LimitReader(f, 1<<20))
		if err != nil || json.Unmarshal(data, &bindings) != nil {
			return errors.New("invalid local bindings file")
		}
	}
	resolved, err := s.Bind(bindings)
	if err != nil {
		return err
	}
	// Exclusive creation protects existing checkouts, dotfiles and prior releases.
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(dir)
		}
	}()
	files := filepath.Join(dir, "files")
	if err = os.Mkdir(files, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(files)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	var env strings.Builder
	for _, f := range resolved.Files {
		if f.Format == "variable" {
			if !envKey.MatchString(f.Name) || strings.ContainsAny(f.Content, "\r\n\x00") {
				return errors.New("environment export requires single-line values")
			}
			fmt.Fprintf(&env, "%s=%s\n", f.Name, f.Content)
			continue
		}
		if !filepath.IsLocal(f.Name) || f.Name != filepath.Base(f.Name) || strings.ContainsAny(f.Name, `/\`) {
			return errors.New("invalid configuration filename")
		}
		file, err := root.OpenFile(f.Name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = file.WriteString(f.Content)
		if err = errors.Join(err, file.Close()); err != nil {
			return err
		}
	}
	if err = os.WriteFile(filepath.Join(dir, "variables.env"), []byte(env.String()), 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "version"), []byte(s.Version+"\n"), 0600); err != nil {
		return err
	}
	complete = true
	return nil
}
