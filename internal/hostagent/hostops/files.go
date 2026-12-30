// Package hostops shares bounded filesystem operations and PTY handling between local executors.
package hostops

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	proto "solomast/internal/platform/deviceproto"
)

const fileLimit = 256 << 10
const transferLimit = 1 << 20

var errDenied = errors.New("operation not permitted")

func revision(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func textFile(root *os.Root, name string) ([]byte, error) {
	data, err := readRegular(root, name, fileLimit)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 {
		return nil, errDenied
	}
	return data, nil
}
func readRegular(root *os.Root, name string, limit int64) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errDenied
	}
	f, err := root.OpenFile(name, os.O_RDONLY|readFlags, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, errDenied
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errDenied
	}
	return data, nil
}

func checkPath(root *os.Root, name string) error {
	if !fs.ValidPath(name) || len(name) > 1024 || strings.ContainsAny(name, "\\\x00\r\n") {
		return errDenied
	}
	// Root confines concurrent renames; hiding links also prevents editing an alias by mistake.
	if name != "." {
		for p := name; p != "."; p = path.Dir(p) {
			info, err := root.Lstat(p)
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) && p == name {
					continue
				}
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return errDenied
			}
		}
	}
	return nil
}

// Files confines restricted operations to an already authorized base.
func Files(base string, in proto.Frame, out *proto.Frame) error {
	root, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return filesAt(root, root, in, out)
}

func filesAt(root, destination *os.Root, in proto.Frame, out *proto.Frame) error {
	name := in.Target
	if name == "" {
		name = "."
	}
	if err := checkPath(root, name); err != nil {
		return err
	}
	if in.Action == "files" {
		dir, err := root.Open(name)
		if err != nil {
			return err
		}
		defer func() { _ = dir.Close() }()
		entries, err := dir.ReadDir(501)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if len(entries) > 500 {
			return errDenied
		}
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil || !utf8.ValidString(entry.Name()) || strings.ContainsAny(entry.Name(), "\\\r\n") || (!info.IsDir() && !info.Mode().IsRegular()) {
				continue
			}
			kind := "file"
			if info.IsDir() {
				kind = "dir"
			}
			out.Rows = append(out.Rows, proto.Row{Name: entry.Name(), Value: kind, Detail: strconv.FormatInt(info.Size(), 10), Extra: info.ModTime().Format("2006-01-02 15:04"), Permissions: info.Mode().String(), Allowed: info.IsDir() || info.Size() <= transferLimit})
		}
		sort.Slice(out.Rows, func(i, j int) bool {
			a, b := out.Rows[i], out.Rows[j]
			if a.Value != b.Value {
				return a.Value < b.Value
			}
			return a.Name < b.Name
		})
		return nil
	}
	if name == "." {
		return errDenied
	}
	switch in.Action {
	case "mkdir":
		return root.Mkdir(name, 0750)
	case "read":
		data, err := textFile(root, name)
		if err != nil {
			return err
		}
		out.Content = string(data)
		out.Revision = revision(data)
		return nil
	case "download", "fileRevision":
		data, err := readRegular(root, name, transferLimit)
		if err != nil {
			return err
		}
		if in.Action == "download" {
			out.Payload = base64.StdEncoding.EncodeToString(data)
		}
		out.Revision = revision(data)
		return nil
	case "upload":
		data, err := base64.StdEncoding.Strict().DecodeString(in.Payload)
		if err != nil || len(data) > transferLimit {
			return errDenied
		}
		return createFile(root, name, data)
	case "move", "copy":
		dest := in.Destination
		if dest == "." || (root == destination && (dest == name || strings.HasPrefix(dest, name+"/"))) || checkPath(destination, dest) != nil {
			return errDenied
		}
		info, err := root.Lstat(name)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if in.Action != "move" || in.Revision != "" {
				return errDenied
			}
		} else {
			data, err := readRegular(root, name, transferLimit)
			if err != nil || revision(data) != in.Revision {
				return errDenied
			}
			if in.Action == "copy" {
				return createFile(destination, dest, data)
			}
		}
		return moveExclusive(root, destination, name, dest)
	case "remove":
		info, err := root.Lstat(name)
		if err != nil {
			return err
		}
		if info.IsDir() && in.Revision != "" {
			return errDenied
		}
		if !info.IsDir() {
			data, err := readRegular(root, name, transferLimit)
			if err != nil || revision(data) != in.Revision {
				return errDenied
			}
		}
		return root.Remove(name)
	case "save":
		if len(in.Content) > fileLimit || strings.IndexByte(in.Content, 0) >= 0 {
			return errDenied
		}
		if in.Revision == "" {
			return createFile(root, name, []byte(in.Content))
		}
		old, err := textFile(root, name)
		if err != nil || revision(old) != in.Revision {
			return errDenied
		}
		info, err := root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
			return errDenied
		}
		// Never expose partially written privileged files under predictable names.
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return err
		}
		tmp := path.Join(path.Dir(name), ".solomast-"+hex.EncodeToString(nonce[:]))
		f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer func() { _ = root.Remove(tmp) }()
		_, err = f.WriteString(in.Content)
		if err == nil {
			err = preserveMetadata(f, info)
		}
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		// Refuse concurrent replacement of the destination.
		current, err := root.Lstat(name)
		if err != nil || !os.SameFile(info, current) {
			return errDenied
		}
		check, err := textFile(root, name)
		if err != nil || revision(check) != in.Revision {
			return errDenied
		}
		return root.Rename(tmp, name)
	}
	return errDenied
}

func createFile(root *os.Root, name string, data []byte) error {
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0640)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	err = errors.Join(writeErr, f.Close())
	if err != nil {
		_ = root.Remove(name)
	}
	return err
}
