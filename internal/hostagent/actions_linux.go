package hostagent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"solomast/internal/hostagent/hostops"

	proto "solomast/internal/platform/deviceproto"
)

var errDenied = errors.New("device operation denied")

const serviceSocket = "/run/solomast-helper.sock"

// RPM distributions install ss under sbin, and older systems may keep ps under /bin.
// Never search the device service's inherited PATH.
func diagnosticPath(name string) (string, error) {
	for _, dir := range []string{"/usr/bin/", "/usr/sbin/", "/bin/", "/sbin/"} {
		path := dir + name
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			return path, err
		}
	}
	return "", os.ErrNotExist
}

func output(ctx context.Context, name string, args ...string) ([]byte, error) {
	path, err := diagnosticPath(name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // Only fixed diagnostic commands and arguments are passed here.
	cmd.Env = []string{"LC_ALL=C", "PATH=/usr/bin:/bin", "SYSTEMD_COLORS=0"}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(pipe, 4<<20))
	_ = pipe.Close()
	end := cmd.Wait()
	if err != nil {
		return nil, err
	}
	return b, end
}

var processName = regexp.MustCompile(`users:\(\("([^"]+)",pid=([0-9]+)`)

func perform(ctx context.Context, in proto.Frame, out *proto.Frame, policy PolicySnapshot) error {
	switch in.Action {
	case "application", "hosting", "drift", "relay":
		if !in.RootAccess || !policy.administrative() || !policy.AllowApps {
			return errDenied
		}
		if err := callHelper(ctx, in, out); err != nil {
			return err
		}
		if in.Action == "hosting" && out.Content == "ready" && (in.Destination == "proof" || in.Destination == "clearProof") {
			// The helper is restricted to Unix sockets. Check the new workers from the unprivileged device.
			return waitForHTTPProofs(ctx, in.Data, in.Destination == "proof", &http.Transport{DisableKeepAlives: true, DisableCompression: true})
		}
		return nil
	case "services":
		data, err := output(ctx, "systemctl", "list-units", "--type=service", "--all", "--no-pager", "--output=json")
		if err != nil {
			return err
		}
		var units []struct{ Unit, Description, Active, Sub string }
		if err = json.Unmarshal(data, &units); err != nil {
			return err
		}
		allowed := make(map[string]bool)
		all := false
		if _, err := os.Stat(serviceSocket); err == nil && policy.PrivilegeMode == PrivilegePersistent {
			all = policy.administrative()
			for name := range strings.FieldsSeq(systemText("/etc/solomast-device/services")) {
				allowed[name] = true
			}
		}
		seen := make(map[string]bool)
		for _, unit := range units {
			seen[unit.Unit] = true
			row := proto.Row{Name: unit.Unit, Value: unit.Active, Detail: unit.Description, Extra: unit.Sub, Allowed: hostops.ServiceName(unit.Unit) && (all || allowed[unit.Unit])}
			delete(allowed, unit.Unit)
			out.Rows = append(out.Rows, row)
		}
		// systemd may unload stopped services. Intersect the remaining grants with installed units.
		if all || len(allowed) > 0 {
			data, err := output(ctx, "systemctl", "list-unit-files", "--type=service", "--no-pager", "--output=json")
			if err != nil {
				return err
			}
			var installed []struct {
				Name  string `json:"unit_file"`
				State string `json:"state"`
			}
			if err := json.Unmarshal(data, &installed); err != nil {
				return err
			}
			for _, unit := range installed {
				if !seen[unit.Name] && (all || allowed[unit.Name]) && hostops.ServiceName(unit.Name) && !strings.HasPrefix(unit.State, "masked") {
					out.Rows = append(out.Rows, proto.Row{Name: unit.Name, Value: "inactive", Extra: "dead", Allowed: true})
				}
			}
		}
	case "processes":
		data, err := output(ctx, "ps", "-eo", "pid=,user=,pcpu=,rss=,comm=", "--sort=-pcpu")
		if err != nil {
			return err
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			a := strings.Fields(line)
			if len(a) < 5 {
				continue
			}
			out.Rows = append(out.Rows, proto.Row{Name: strings.Join(a[4:], " "), Value: a[0], Detail: a[1], Extra: a[2] + " " + a[3]})
			if len(out.Rows) >= 2000 {
				break
			}
		}
	case "ports":
		data, err := output(ctx, "ss", "-H", "-lntup")
		if err != nil {
			return err
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			a := strings.Fields(line)
			if len(a) < 6 {
				continue
			}
			name := ""
			if parts := processName.FindStringSubmatch(line); parts != nil {
				name = parts[1] + " · " + parts[2]
			}
			out.Rows = append(out.Rows, proto.Row{Name: a[4], Value: strings.ToUpper(a[0]), Detail: a[1], Extra: name})
		}
	case "files", "read", "save", "mkdir", "remove", "move", "copy", "upload", "download", "fileRevision":
		if policy.administrative() != in.RootAccess {
			return errDenied
		}
		if policy.administrative() {
			return callHelper(ctx, in, out)
		}
		if policy.HostingMode == HostingModeFull {
			return hostops.HostFiles(in, out, false)
		}
		root := policy.restrictedRoot
		if root == "" {
			root = "/srv/solomast"
		}
		return hostops.Files(root, in, out)
	case "start", "stop", "restart":
		if policy.PrivilegeMode != PrivilegePersistent || policy.administrative() != in.RootAccess || !hostops.ServiceName(in.Target) {
			return errDenied
		}
		return callHelper(ctx, in, out)
	default:
		return errDenied
	}
	return nil
}

func callHelper(ctx context.Context, in proto.Frame, out *proto.Frame) error {
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", serviceSocket)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	timeout := 10 * time.Second
	if in.Action == "application" || in.Action == "hosting" {
		timeout = 250 * time.Second
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err = json.NewEncoder(conn).Encode(in); err != nil {
		return err
	}
	var response proto.Frame
	if json.NewDecoder(io.LimitReader(conn, 2<<20)).Decode(&response) != nil ||
		response.Kind != "result" || response.ID != in.ID || response.Error != "" {
		return errDenied
	}
	*out = response
	return nil
}
