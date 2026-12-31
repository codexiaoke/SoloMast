package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"
	"solomast/internal/appstore"
)

func runApps(args []string, out io.Writer) error {
	if len(args) != 2 || args[0] != "index" {
		return errors.New("usage: solomast apps index <dir>")
	}
	root, err := os.OpenRoot(args[1])
	if err != nil {
		return fmt.Errorf("open template repository: %w", err)
	}
	defer func() { _ = root.Close() }()
	var releases []appstore.Release
	total := 0
	for _, section := range []string{"apps", "stacks"} {
		dirs, err := fs.ReadDir(root.FS(), section)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("list %s: %w", section, err)
		}
		for _, d := range dirs {
			if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
				continue
			}
			base := path.Join(section, d.Name())
			var meta struct {
				Name, Category, Description, Website string
				Versions                             []string
			}
			if err := readTemplate(root, path.Join(base, "app.yaml"), &meta); err != nil {
				return err
			}
			if len(meta.Versions) == 0 {
				return fmt.Errorf("missing versions in %s", base)
			}
			for _, version := range meta.Versions {
				if !fs.ValidPath(version) || version == "." || strings.ContainsAny(version, "/\\") {
					return fmt.Errorf("invalid version in %s", base)
				}
				dir := path.Join(base, "versions", version)
				var manifest struct {
					Memory     int `yaml:"memoryMB"`
					Disk       int `yaml:"diskMB"`
					Notes      string
					Parameters []appstore.Parameter
				}
				if err := readTemplate(root, path.Join(dir, "manifest.yaml"), &manifest); err != nil {
					return err
				}
				var compose string
				if err := readTemplate(root, path.Join(dir, "compose.yaml"), &compose); err != nil {
					return err
				}
				total += len(compose)
				if len(releases) >= 300 || total > 1<<20 {
					return errors.New("catalog exceeds the import limit")
				}
				releases = append(releases, appstore.Release{App: d.Name(), Name: meta.Name, Category: meta.Category, Description: meta.Description, Website: meta.Website, Version: version, Notes: manifest.Notes, MemoryMB: manifest.Memory, DiskMB: manifest.Disk, Parameters: manifest.Parameters, Compose: compose})
			}
		}
	}
	data, err := appstore.BuildIndex(releases)
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	return err
}

func readTemplate(root *os.Root, name string, target any) error {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return fmt.Errorf("missing, oversized or non-regular file: %s", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("open %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, 64<<10+1))
	if err != nil || len(data) > 64<<10 {
		return fmt.Errorf("cannot read %s", name)
	}
	if text, ok := target.(*string); ok {
		*text = string(data)
		return nil
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if dec.Decode(target) != nil || dec.Decode(new(any)) != io.EOF {
		return fmt.Errorf("invalid metadata in %s", name)
	}
	return nil
}
