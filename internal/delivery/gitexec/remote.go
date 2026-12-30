package gitexec

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

const (
	probeLimit = 8 << 20
	heads      = "refs/heads/"
	tags       = "refs/tags/"
)

// Never include remote-controlled stderr or a command environment in caller errors.
func remoteOutput(ctx context.Context, cmd *exec.Cmd, limit int64) ([]byte, error) {
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	// A transport descendant can keep stdout open after the parent Git process exits.
	stop := context.AfterFunc(ctx, func() { _ = out.Close() })
	defer stop()
	data, readErr := io.ReadAll(io.LimitReader(out, limit+1))
	_ = out.Close()
	if readErr != nil || int64(len(data)) > limit {
		_ = cmd.Process.Kill()
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if readErr != nil {
		return nil, readErr
	}
	if int64(len(data)) > limit {
		return nil, ErrFileTooLarge
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// A per-command CONNECT tunnel pins every HTTPS connection to a checked IP,
// including requests for alternates. Git still verifies TLS against the original
// hostname. This also works with Git versions that ignore http.curloptResolve.
func pinnedProxy(ctx context.Context, host, endpoint string) (string, func(), error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	wg.Go(func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			select {
			case slots <- struct{}{}:
				wg.Go(func() {
					defer func() { <-slots; _ = client.Close() }()
					tunnelHTTPS(ctx, client, host, endpoint)
				})
			default:
				_ = client.Close()
			}
		}
	})
	return "http://" + listener.Addr().String(), func() {
		cancel()
		_ = listener.Close()
		wg.Wait()
	}, nil
}

func tunnelHTTPS(ctx context.Context, client net.Conn, host, endpoint string) {
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()
	_ = client.SetReadDeadline(time.Now().Add(5 * time.Second))
	req, err := http.ReadRequest(bufio.NewReader(io.LimitReader(client, 8192)))
	if err != nil {
		return
	}
	defer func() { _ = req.Body.Close() }()
	if req.Method != http.MethodConnect || !strings.EqualFold(req.Host, host) || req.Body != http.NoBody {
		return
	}
	_ = client.SetReadDeadline(time.Time{})
	upstream, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return
	}
	defer func() { _ = upstream.Close() }()
	stopUpstream := context.AfterFunc(ctx, func() { _ = upstream.Close() })
	defer stopUpstream()
	if _, err = io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(upstream, client)
		_ = upstream.Close()
	}()
	_, _ = io.Copy(client, upstream)
	_ = client.Close()
	<-done
}

const promptScript = `#!/bin/sh
case "$1" in
  Username*) printf '%s\n' "$SOLOMAST_USERNAME" ;;
  Password*) printf '%s\n' "$SOLOMAST_TOKEN" ;;
  *) exit 1 ;;
esac
`

func httpsAuth(cmd *exec.Cmd, dir string, auth delivery.RemoteAuth) error {
	if len(auth.SSHPrivateKey) != 0 || auth.KnownHostLine != "" || auth.HostKeyFingerprint != "" ||
		(auth.Username == "") != (auth.Token == "") || strings.ContainsAny(auth.Username, ":\r\n\x00") || strings.ContainsAny(auth.Token, "\r\n\x00") {
		return errors.New("invalid HTTPS credentials")
	}
	if auth.Token == "" {
		return nil
	}
	path := filepath.Join(dir, "askpass")
	if err := os.WriteFile(path, []byte(promptScript), 0600); err != nil {
		return err
	}
	//nolint:gosec // G302: only the service account may execute the one-use credential helper.
	if err := os.Chmod(path, 0700); err != nil {
		return err
	}
	cmd.Env = append(cmd.Env, "GIT_ASKPASS="+path, "SOLOMAST_USERNAME="+auth.Username, "SOLOMAST_TOKEN="+auth.Token)
	return nil
}

// A fingerprint alone authorizes only a matching scanned key, never trust on first use.
func pinnedHostKey(ctx context.Context, l delivery.RemoteLocator, ip netip.Addr, auth delivery.RemoteAuth) (ssh.PublicKey, error) {
	mismatch := errors.New("unverified SSH host key")
	if auth.KnownHostLine != "" {
		marker, hosts, key, _, rest, err := ssh.ParseKnownHosts([]byte(strings.TrimSpace(auth.KnownHostLine)))
		host := l.Host
		if l.Port != 22 {
			host = "[" + host + "]:" + strconv.Itoa(l.Port)
		}
		if err != nil || marker != "" || len(rest) != 0 || !slices.Contains(hosts, host) ||
			auth.HostKeyFingerprint != "" && ssh.FingerprintSHA256(key) != auth.HostKeyFingerprint {
			return nil, mismatch
		}
		return key, nil
	}
	if !strings.HasPrefix(auth.HostKeyFingerprint, "SHA256:") {
		return nil, mismatch
	}
	//nolint:gosec // G204: arguments are a validated decimal port and a policy-approved numeric IP.
	cmd := exec.CommandContext(ctx, "/usr/bin/ssh-keyscan", "-T", "5", "-p", strconv.Itoa(l.Port), ip.String())
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C"}
	out, err := remoteOutput(ctx, cmd, 64<<10)
	if err != nil {
		return nil, err
	}
	for line := range bytes.Lines(out) {
		_, _, key, _, _, parseErr := ssh.ParseKnownHosts(line)
		if parseErr == nil && ssh.FingerprintSHA256(key) == auth.HostKeyFingerprint {
			return key, nil
		}
	}
	return nil, mismatch
}

// The command is constant. No path, login or host supplied by the caller is shell source.
const sshCommand = `/usr/bin/ssh -F /dev/null -i "$SOLOMAST_AUTH/key" -o UserKnownHostsFile="$SOLOMAST_AUTH/known_hosts" -o GlobalKnownHostsFile=/dev/null -o HostName="$SOLOMAST_IP" -o HostKeyAlias=solomast-source -o StrictHostKeyChecking=yes -o IdentitiesOnly=yes -o BatchMode=yes -o IdentityAgent=none -o ForwardAgent=no -o PermitLocalCommand=no -o ClearAllForwardings=yes -o UpdateHostKeys=no -o ConnectTimeout=10 -o User="$SOLOMAST_LOGIN"`

func sshAuth(ctx context.Context, cmd *exec.Cmd, dir string, l delivery.RemoteLocator, ip netip.Addr, auth delivery.RemoteAuth) error {
	if len(auth.SSHPrivateKey) == 0 || auth.Username != "" || auth.Token != "" {
		return errors.New("invalid SSH credentials")
	}
	key, err := pinnedHostKey(ctx, l, ip, auth)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "key"), auth.SSHPrivateKey, 0600); err != nil {
		return err
	}
	line := append([]byte("solomast-source "), ssh.MarshalAuthorizedKey(key)...)
	if err = os.WriteFile(filepath.Join(dir, "known_hosts"), line, 0600); err != nil {
		return err
	}
	login := l.User
	if login == "" {
		login = "git"
	}
	cmd.Env = append(cmd.Env, "SOLOMAST_LOGIN="+login, "GIT_SSH_COMMAND="+sshCommand, "GIT_SSH_VARIANT=ssh", "SOLOMAST_IP="+ip.String(), "SOLOMAST_AUTH="+dir)
	return nil
}

func (s *Storage) remoteGit(ctx context.Context, l delivery.RemoteLocator, auth delivery.RemoteAuth, policy delivery.OutboundPolicy, beforeStart func(context.Context) error, args ...string) ([]byte, error) {
	// Public struct fields may have been reconstructed from persisted preview data.
	if parsed, err := delivery.ParseRemoteLocator(l.RedactedURL()); err != nil || parsed != l {
		return nil, errors.New("invalid Git remote")
	}
	ips, err := delivery.ValidateOutboundHost(ctx, l.Host, l.Port, policy, nil)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("/tmp", "solomast-remote-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	base := []string{"-c", "core.hooksPath=/dev/null", "-c", "credential.helper=", "-c", "http.followRedirects=false", "-c", "http.sslVerify=true",
		"-c", "transfer.bundleURI=false", "-c", "fetch.fsckObjects=true"}
	if l.Scheme == "https" {
		port := strconv.Itoa(l.Port)
		proxy, closeProxy, err := pinnedProxy(ctx, net.JoinHostPort(l.Host, port), net.JoinHostPort(ips[0].String(), port))
		if err != nil {
			return nil, err
		}
		defer closeProxy()
		base = append(base, "-c", "http.proxy="+proxy)
		if policy.TestCAFile != "" {
			if !policy.AllowLoopbackForTest || !ips[0].IsLoopback() || !filepath.IsAbs(policy.TestCAFile) {
				return nil, errors.New("test CA restricted to loopback")
			}
			base = append(base, "-c", "http.sslCAInfo="+policy.TestCAFile)
		}
	}
	cmd := s.command(ctx, append(base, args...)...)
	// Prevent discovery of a parent repository's config or the service user's .netrc.
	cmd.Dir = dir
	cmd.Env = append(cmd.Env, "HOME="+dir, "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir), "GIT_ALLOW_PROTOCOL=https:ssh", "GIT_LFS_SKIP_SMUDGE=1")
	if l.Scheme == "https" {
		err = httpsAuth(cmd, dir, auth)
	} else {
		err = sshAuth(ctx, cmd, dir, l, ips[0], auth)
	}
	if err != nil {
		return nil, err
	}
	// DNS pinning and credential preparation may outlive permission to publish.
	if beforeStart != nil {
		if err = beforeStart(ctx); err != nil {
			return nil, err
		}
	}
	return remoteOutput(ctx, cmd, probeLimit)
}

// ProbeRemote snapshots advertised heads and tags without fetching objects.
func (s *Storage) ProbeRemote(ctx context.Context, l delivery.RemoteLocator, auth delivery.RemoteAuth, policy delivery.OutboundPolicy) (delivery.RemoteProbeResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	out, err := s.remoteGit(ctx, l, auth, policy, nil, "ls-remote", "--symref", "--", l.RedactedURL())
	if err != nil {
		return delivery.RemoteProbeResult{}, fmt.Errorf("probe Git remote: %w", err)
	}
	return parseRemoteRefs(l, string(out))
}

func validRemoteRef(name string) bool {
	if len(name) > 1024 || !utf8.ValidString(name) || strings.ContainsAny(name, " ~^:?*[\\") ||
		strings.Contains(name, "..") || strings.Contains(name, "@{") || strings.HasSuffix(name, ".") ||
		strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || part[0] == '.' || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

func parseRemoteRefs(l delivery.RemoteLocator, out string) (delivery.RemoteProbeResult, error) {
	p := delivery.RemoteProbeResult{Locator: l}
	seen := make(map[string]string)
	for raw := range strings.Lines(out) {
		line := strings.TrimSuffix(raw, "\n")
		if format, ok := strings.CutPrefix(line, "object-format="); ok {
			if format != "sha1" && format != "sha256" || p.ObjectFormat != "" && p.ObjectFormat != format {
				return p, errMalformed
			}
			p.ObjectFormat = format
			continue
		}
		oid, name, ok := strings.Cut(line, "\t")
		if !ok {
			return p, errMalformed
		}
		if target, symref := strings.CutPrefix(oid, "ref: "); symref {
			if name == "HEAD" && strings.HasPrefix(target, heads) && validRemoteRef(target) {
				p.DefaultBranch = strings.TrimPrefix(target, heads)
			}
			continue
		}
		if !fullOID(oid) || seen[name] != "" {
			return p, errMalformed
		}
		format := "sha1"
		if len(oid) == 64 {
			format = "sha256"
		}
		if p.ObjectFormat != "" && format != p.ObjectFormat {
			return p, errMalformed
		}
		p.ObjectFormat = format
		seen[name] = oid
		ref := delivery.RemoteRef{Name: name, OID: oid}
		switch {
		case name == "HEAD":
			continue
		case strings.HasPrefix(name, heads):
			p.Branches = append(p.Branches, ref)
		case strings.HasPrefix(name, tags):
			if strings.HasSuffix(name, "^{}") {
				continue
			}
			p.Tags = append(p.Tags, ref)
		default:
			p.SkippedInternalRefCount++
			continue
		}
		if !validRemoteRef(name) {
			return p, errMalformed
		}
	}
	for i, ref := range p.Tags {
		peeled := seen[ref.Name+"^{}"]
		p.Tags[i].PeeledOID = peeled
		p.Tags[i].IsAnnotatedTag = peeled != ""
	}
	if p.ObjectFormat == "" {
		p.ObjectFormat = "sha1"
	}
	return p, nil
}

func selectRefs(available []delivery.RemoteRef, prefix string, names []string, all bool) ([]delivery.RemoteRef, error) {
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		if !strings.HasPrefix(name, "refs/") {
			name = prefix + name
		}
		wanted[name] = true
	}
	var selected []delivery.RemoteRef
	for _, ref := range available {
		if !all && !wanted[ref.Name] {
			continue
		}
		if !strings.HasPrefix(ref.Name, prefix) || !validRemoteRef(ref.Name) || !fullOID(ref.OID) ||
			ref.IsAnnotatedTag != (ref.PeeledOID != "") || ref.IsAnnotatedTag && (prefix != tags || !fullOID(ref.PeeledOID)) {
			return nil, errMalformed
		}
		delete(wanted, ref.Name)
		selected = append(selected, ref)
	}
	if len(wanted) != 0 {
		return nil, ErrRefNotFound
	}
	return selected, nil
}

func (s *Storage) stagingPath(opID string, create bool) (string, error) {
	if _, err := id.ParseOperation(opID); err != nil {
		return "", err
	}
	if err := s.check(); err != nil {
		return "", err
	}
	base := filepath.Join(s.root, "staging")
	if create {
		if err := os.Mkdir(base, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	st, err := os.Lstat(base)
	if err != nil {
		return "", err
	}
	if !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return "", errors.New("private staging directory required")
	}
	return filepath.Join(base, opID), nil
}

// StageImport fetches only the reviewed identities into a new, private bare repository.
// Incomplete but verified imports remain available for diagnosis until cleanup.
func (s *Storage) StageImport(ctx context.Context, opID string, target delivery.Repository, l delivery.RemoteLocator,
	selection delivery.ImportSelection, auth delivery.RemoteAuth, policy delivery.OutboundPolicy) (delivery.ImportVerification, error) {
	v := delivery.ImportVerification{OperationID: opID}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if _, err := id.ParseWorkspace(target.WorkspaceID); err != nil {
		return v, err
	}
	dst, err := s.path(target)
	if err != nil {
		return v, err
	}
	if _, err = os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		return v, errors.New("unavailable Git import target")
	}
	dir, err := s.stagingPath(opID, true)
	if err != nil {
		return v, err
	}
	// Exclusive creation prevents a retry from taking ownership of an earlier attempt.
	if err = os.Mkdir(dir, 0700); err != nil {
		return v, err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(dir)
		}
	}()

	var preview delivery.RemoteProbeResult
	if selection.Snapshot != nil {
		preview = *selection.Snapshot
		if preview.Locator != l {
			return v, errors.New("mismatched Git preview source")
		}
	} else {
		preview, err = s.ProbeRemote(ctx, l, auth, policy)
		if err != nil {
			return v, err
		}
	}
	v.ObjectFormat = preview.ObjectFormat
	if v.ObjectFormat != "sha1" && v.ObjectFormat != "sha256" {
		return v, errors.New("unsupported Git object format")
	}
	all := len(selection.Branches) == 0 && len(selection.Tags) == 0
	branches, err := selectRefs(preview.Branches, heads, selection.Branches, all)
	if err != nil {
		return v, err
	}
	tagRefs, err := selectRefs(preview.Tags, tags, selection.Tags, all)
	if err != nil {
		return v, err
	}
	branch := target.DefaultBranch
	if branch == "" {
		branch = preview.DefaultBranch
		if len(branches) != 0 && !slices.ContainsFunc(branches, func(r delivery.RemoteRef) bool { return r.Name == heads+branch }) {
			branch = strings.TrimPrefix(branches[0].Name, heads)
		}
		if branch == "" {
			branch = "main"
		}
	}
	if !delivery.ValidBranch(branch) {
		return v, ErrInvalidQuery
	}
	if err = s.command(ctx, "-c", "core.hooksPath=/dev/null", "init", "--bare", "--template=", "--object-format="+v.ObjectFormat, "--initial-branch="+branch, dir).Run(); err != nil {
		return v, fmt.Errorf("initialize %s import: %w", v.ObjectFormat, err)
	}
	refs := slices.Concat(branches, tagRefs)
	if len(refs) > 0 {
		args := []string{"--git-dir=" + dir, "fetch", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--no-auto-maintenance", "--", l.RedactedURL()}
		// Fetch immutable source OIDs. A moving branch must never substitute an unreviewed tip.
		for _, r := range refs {
			args = append(args, r.OID+":"+r.Name)
		}
		if _, err = s.remoteGit(ctx, l, auth, policy, nil, args...); err != nil {
			return v, fmt.Errorf("fetch import: %w", err)
		}
	}
	b := browseRepo{s, dir}
	listing, digest, err := stagedRefs(ctx, b, opID, target)
	if err != nil {
		return v, err
	}
	if err = verifyImportedRefs(ctx, b, listing, refs); err != nil {
		return v, err
	}
	v.ImportedBranches, v.ImportedTags = branches, tagRefs
	if err = b.command(ctx, "-c", "core.hooksPath=/dev/null", "fsck", "--full", "--strict").Run(); err != nil {
		return v, fmt.Errorf("verify Git objects: %w", err)
	}
	v.FsckPassed = true
	v.MissingLFS, err = missingLFS(ctx, b)
	if err != nil {
		return v, fmt.Errorf("scan Git LFS history: %w", err)
	}
	v.Submodules, err = tipSubmodules(ctx, b, refs)
	if err != nil {
		return v, fmt.Errorf("inspect Git submodules: %w", err)
	}
	current, err := s.ProbeRemote(ctx, l, auth, policy)
	if err != nil {
		return v, err
	}
	v.DriftedRefs = sourceDrift(refs, current)
	if err = os.WriteFile(filepath.Join(dir, "solomast-id"), []byte(identity(target)), 0600); err != nil {
		return v, err
	}
	if len(v.MissingLFS) == 0 && len(v.DriftedRefs) == 0 && current.ObjectFormat == v.ObjectFormat {
		// An identity marker alone must not authorize publication after interruption or partial verification.
		if err = os.WriteFile(filepath.Join(dir, "solomast-import-ready"), digest, 0600); err != nil {
			return v, err
		}
		v.ReadyToPublish = true
	}
	keep = true
	return v, nil
}

// Bind publication to the exact refs inspected before the potentially long history scan.
func stagedRefs(ctx context.Context, b browseRepo, opID string, target delivery.Repository) (string, []byte, error) {
	if _, err := os.Lstat(filepath.Join(b.dir, "shallow")); !errors.Is(err, os.ErrNotExist) {
		return "", nil, errors.New("shallow Git import")
	}
	head, err := b.output(ctx, "symbolic-ref", "HEAD")
	if err != nil || target.DefaultBranch != "" && head != heads+target.DefaultBranch+"\n" {
		return "", nil, errors.New("unexpected import HEAD")
	}
	out, err := b.output(ctx, "for-each-ref", "--format=%(refname) %(objectname) %(objecttype)")
	if err != nil {
		return "", nil, err
	}
	digest := sha256.Sum256([]byte(opID + "\n" + identity(target) + head + out))
	return out, digest[:], nil
}

func verifyImportedRefs(ctx context.Context, b browseRepo, out string, refs []delivery.RemoteRef) error {
	expected := make(map[string]delivery.RemoteRef, len(refs))
	for _, ref := range refs {
		expected[ref.Name] = ref
	}
	mismatch := errors.New("import differs from selected Git refs")
	if len(expected) != len(refs) {
		return mismatch
	}
	for line := range strings.Lines(out) {
		parts := strings.Fields(line)
		if len(parts) != 3 {
			return errMalformed
		}
		ref, ok := expected[parts[0]]
		if !ok || ref.OID != parts[1] {
			return mismatch
		}
		delete(expected, ref.Name)
		if !ref.IsAnnotatedTag {
			if parts[2] != "commit" {
				return mismatch
			}
			continue
		}
		kind, err := b.output(ctx, "cat-file", "-t", ref.OID)
		if err != nil || kind != "tag\n" {
			return mismatch
		}
		peeled, err := b.output(ctx, "rev-parse", "--verify", "--end-of-options", ref.OID+"^{commit}")
		if err != nil || strings.TrimSpace(peeled) != ref.PeeledOID {
			return mismatch
		}
	}
	if len(expected) != 0 {
		return mismatch
	}
	return nil
}

func sourceDrift(refs []delivery.RemoteRef, current delivery.RemoteProbeResult) []delivery.RefDrift {
	now := make(map[string]string)
	for _, ref := range slices.Concat(current.Branches, current.Tags) {
		now[ref.Name] = ref.OID
	}
	var changes []delivery.RefDrift
	for _, ref := range refs {
		if oid := now[ref.Name]; oid != ref.OID {
			changes = append(changes, delivery.RefDrift{Name: ref.Name, ExpectedOID: ref.OID, CurrentOID: oid})
		}
	}
	return changes
}

// PublishStagedImport makes a verified repository visible with a single same-volume rename.
func (s *Storage) PublishStagedImport(ctx context.Context, opID string, target delivery.Repository) error {
	dst, err := s.path(target)
	if err != nil {
		return err
	}
	dir, err := s.stagingPath(opID, false)
	if err != nil {
		return err
	}
	if err = checkRepository(dir, target); err != nil {
		return err
	}
	ready, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "solomast-import-ready")))
	if err != nil {
		return errors.New("import not ready to publish")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	_, digest, err := stagedRefs(ctx, browseRepo{s, dir}, opID, target)
	if err != nil || !bytes.Equal(ready, digest) {
		return errors.New("staged Git repository changed after verification")
	}
	if _, err = os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		return errors.New("unavailable Git import target")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(dir, dst)
}

// CleanupStaging removes only a server-issued operation directory and tolerates retries.
func (s *Storage) CleanupStaging(opID string) error {
	dir, err := s.stagingPath(opID, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

var lfsPointer = regexp.MustCompile(`^version https://git-lfs\.github\.com/spec/v1\r?\n(?:ext-[^\r\n]+\r?\n)*oid sha256:([0-9a-f]{64})\r?\nsize ([0-9]+)\r?\n?$`)

// Inspect each changed regular blob once, including files gone from every tip.
// NUL framing keeps tabs, newlines and Git's path quoting out of the parser.
func missingLFS(ctx context.Context, b browseRepo) ([]delivery.LFSPointerRef, error) {
	return revisionLFS(ctx, b, "--all")
}

func revisionLFS(ctx context.Context, b browseRepo, revs ...string) ([]delivery.LFSPointerRef, error) {
	if len(revs) == 0 {
		return nil, nil
	}
	args := []string{"log", "--format=%H", "--raw", "--root", "-m", "-z", "--no-renames", "--no-abbrev", "--diff-filter=AMT"}
	out, over, err := b.read(ctx, 64<<20, append(append(args, revs...), "--")...)
	if err != nil {
		return nil, err
	}
	if over {
		return nil, ErrFileTooLarge
	}
	locations := make(map[string]delivery.LFSPointerRef)
	var ids []string
	var commit, blob string
	for record := range strings.SplitSeq(string(out), "\x00") {
		if blob != "" {
			if _, ok := locations[blob]; !ok && blob != "-" {
				locations[blob] = delivery.LFSPointerRef{CommitOID: commit, Path: record}
				ids = append(ids, blob)
			}
			blob = ""
			continue
		}
		if record == "" {
			continue
		}
		if fullOID(record) {
			commit = record
			continue
		}
		entry := strings.Fields(record)
		if commit == "" || len(entry) != 5 || !fullOID(entry[3]) {
			return nil, errMalformed
		}
		blob = "-"
		if strings.HasPrefix(entry[1], "100") {
			blob = entry[3]
		}
	}
	if blob != "" {
		return nil, errMalformed
	}
	var missing []delivery.LFSPointerRef
	seen := make(map[string]int64)
	for batch := range slices.Chunk(ids, 2048) {
		pointers, err := scanPointers(ctx, b, batch, locations)
		if err != nil {
			return nil, err
		}
		for _, p := range pointers {
			if size, ok := seen[p.OID]; ok {
				if size != p.Size {
					return nil, delivery.ErrLFSSizeMismatch
				}
				continue
			}
			missing = append(missing, p)
			seen[p.OID] = p.Size
		}
	}
	return missing, nil
}

func scanPointers(ctx context.Context, b browseRepo, ids []string, locations map[string]delivery.LFSPointerRef) ([]delivery.LFSPointerRef, error) {
	batch := func(option string, oids []string) ([]byte, error) {
		cmd := b.command(ctx, "cat-file", option)
		cmd.Stdin = strings.NewReader(strings.Join(oids, "\n") + "\n")
		return remoteOutput(ctx, cmd, metadataLimit)
	}
	// Size-check before requesting contents so normal multi-GB blobs never enter Go memory.
	sizes, err := batch("--batch-check=%(objectsize)", ids)
	if err != nil {
		return nil, err
	}
	lines := strings.Fields(string(sizes))
	if len(lines) != len(ids) {
		return nil, errMalformed
	}
	var small []string
	for i, size := range lines {
		n, err := strconv.ParseInt(size, 10, 64)
		if err != nil {
			return nil, errMalformed
		}
		if n >= 120 && n <= 1024 {
			small = append(small, ids[i])
		}
	}
	if len(small) == 0 {
		return nil, nil
	}
	out, err := batch("--batch", small)
	if err != nil {
		return nil, err
	}
	var pointers []delivery.LFSPointerRef
	for _, oid := range small {
		header, rest, ok := bytes.Cut(out, []byte{'\n'})
		fields := strings.Fields(string(header))
		if !ok || len(fields) != 3 || fields[0] != oid || fields[1] != "blob" {
			return nil, errMalformed
		}
		n, err := strconv.Atoi(fields[2])
		if err != nil || n < 0 || n >= len(rest) || rest[n] != '\n' {
			return nil, errMalformed
		}
		match := lfsPointer.FindSubmatch(rest[:n])
		out = rest[n+1:]
		if match == nil {
			continue
		}
		p := locations[oid]
		p.OID = string(match[1])
		p.Size, err = strconv.ParseInt(string(match[2]), 10, 64)
		if err != nil {
			return nil, errMalformed
		}
		pointers = append(pointers, p)
	}
	return pointers, nil
}

func tipSubmodules(ctx context.Context, b browseRepo, refs []delivery.RemoteRef) ([]delivery.SubmoduleRef, error) {
	seen := make(map[string]bool)
	var result []delivery.SubmoduleRef
	for _, ref := range refs {
		tip := ref.OID
		if ref.IsAnnotatedTag {
			tip = ref.PeeledOID
		}
		if seen[tip] {
			continue
		}
		seen[tip] = true
		entries, err := b.entries(ctx, tip, ".gitmodules")
		if err != nil {
			return nil, err
		}
		if len(entries) == 0 {
			continue
		}
		if len(entries) != 1 || entries[0].Type != "blob" || entries[0].Size > metadataLimit {
			return nil, errMalformed
		}
		// Let Git handle quoting, but never follow includes or run a submodule command.
		out, err := b.output(ctx, "config", "--no-includes", "--blob="+entries[0].OID, "-z", "--list")
		if err != nil {
			return nil, err
		}
		modules := make(map[string]delivery.SubmoduleRef)
		var names []string
		for pair := range strings.SplitSeq(out, "\x00") {
			key, value, _ := strings.Cut(pair, "\n")
			if !strings.HasPrefix(key, "submodule.") {
				continue
			}
			dot := strings.LastIndexByte(key, '.')
			name, field := key[:dot], key[dot+1:]
			if field != "path" && field != "url" {
				continue
			}
			m, ok := modules[name]
			if !ok {
				names = append(names, name)
			}
			m.CommitOID = tip
			if field == "path" {
				m.Path = value
			} else {
				m.URL = value
			}
			modules[name] = m
		}
		for _, name := range names {
			m := modules[name]
			if !validPath(m.Path) || strings.IndexFunc(m.Path, unicode.IsControl) >= 0 || m.URL == "" || strings.IndexFunc(m.URL, unicode.IsControl) >= 0 {
				continue
			}
			if strings.HasPrefix(m.URL, "../") || strings.HasPrefix(m.URL, "./") {
				if strings.ContainsAny(m.URL, "?#:\\") || strings.Contains(m.URL, "//") {
					continue
				}
			} else {
				l, err := delivery.ParseRemoteLocator(m.URL)
				if err != nil {
					continue
				}
				m.URL = l.RedactedURL()
			}
			result = append(result, m)
		}
	}
	return result, nil
}
