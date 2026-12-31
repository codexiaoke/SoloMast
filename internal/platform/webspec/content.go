package webspec

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"io"
	"io/fs"
	"strings"
)

// CheckContent bounds the expanded archive before staging anything on disk.
func (s Spec) CheckContent() error { return s.Files(func(string, []byte) error { return nil }) }

// Files enumerates regular website files only, with no symlinks or hidden directories.
func (s Spec) Files(write func(string, []byte) error) error {
	if len(s.Content) == 0 || len(s.Content) > 768<<10 {
		return errInvalid
	}
	if s.Format == "html" || s.Format == "" {
		return write("index.html", []byte(s.Content))
	}
	if s.Format != "zip" {
		return errInvalid
	}
	raw, err := base64.StdEncoding.DecodeString(s.Content)
	if err != nil {
		return errInvalid
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(z.File) > 1024 {
		return errInvalid
	}
	left := int64(12 << 20)
	seen := map[string]bool{}
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !fs.ValidPath(f.Name) || strings.ContainsAny(f.Name, "\\\x00") || strings.Contains("/"+f.Name, "/.") || !f.Mode().IsRegular() || seen[f.Name] {
			return errInvalid
		}
		seen[f.Name] = true
		r, e := f.Open()
		if e != nil {
			return errInvalid
		}
		b, e := io.ReadAll(io.LimitReader(r, left+1))
		_ = r.Close()
		left -= int64(len(b))
		if e != nil || left < 0 {
			return errInvalid
		}
		if e = write(f.Name, b); e != nil {
			return e
		}
	}
	if len(seen) == 0 {
		return errInvalid
	}
	return nil
}
