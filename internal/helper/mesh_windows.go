package helper

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"

	"solomast/internal/platform/meshspec"
)

const meshCoreName = "easytier-core.exe"

// ServeMesh only starts under the Service Control Manager.
func ServeMesh(_ context.Context) error {
	ok, err := svc.IsWindowsService()
	if err != nil || !ok {
		return ErrActionNotAllowed
	}
	return svc.Run("SoloMastMesh", &meshService{})
}

func adminSID(sid *windows.SID) bool {
	return sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid)
}

func privateFile(path string, _ os.FileInfo) bool {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	if err != nil || !adminSID(owner) {
		return false
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount == 0 {
		return false
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return false
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart)) //nolint:gosec // G103: The checked ACCESS_ALLOWED_ACE stores an inline SID at SidStart.
		if !adminSID(sid) {
			return false
		}
	}
	return true
}

func (s *meshService) listen() (net.Listener, error) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return nil, err
	}
	s.base = filepath.Join(root, "SoloMast", "Mesh")
	dir := filepath.Join(s.base, "private")
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() || !privateFile(dir, info) {
		return nil, ErrActionNotAllowed
	}
	raw, err := approvedFile(filepath.Join(dir, "account"))
	if err != nil {
		return nil, err
	}
	sid, err := windows.StringToSid(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, err
	}
	s.owner = sid.String()
	return winio.ListenPipe(meshspec.TunnelSocket, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;GRGW;;;" + s.owner + ")"})
}

// Execute owns the lifetime of all sessions under Windows service stop and shutdown.
func (s *meshService) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	ln, err := s.listen()
	if err != nil {
		return false, 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.serve(ctx, ln) }()
	current := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	status <- current
	for {
		select {
		case err := <-done:
			if err != nil {
				return false, 1
			}
			return false, 0
		case r, open := <-requests:
			if !open || r.Cmd == svc.Stop || r.Cmd == svc.Shutdown {
				status <- svc.Status{State: svc.StopPending}
				cancel()
				if err := <-done; err != nil {
					return false, 1
				}
				return false, 0
			}
			if r.Cmd == svc.Interrogate {
				status <- current
			}
		}
	}
}

func (s *meshService) verifyAgent(_ context.Context, c net.Conn) bool {
	pipe, ok := c.(interface{ Fd() uintptr })
	var pid uint32
	if !ok || windows.GetNamedPipeClientProcessId(windows.Handle(pipe.Fd()), &pid) != nil || pid == 0 {
		return false
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(proc) }()
	var token windows.Token
	if windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &token) != nil {
		return false
	}
	defer func() { _ = token.Close() }()
	user, err := token.GetTokenUser()
	if err != nil || user.User.Sid.String() != s.owner {
		return false
	}
	path := make([]uint16, 32768)
	size := uint32(32768)
	// Only the machine-installed agent in the protected Program Files directory may request a session.
	return windows.QueryFullProcessImageName(proc, 0, &path[0], &size) == nil && strings.EqualFold(windows.UTF16ToString(path[:size]), filepath.Join(s.base, "solomast-device.exe"))
}

func (s *meshService) coreCommand(ctx context.Context, dir string, args []string) *exec.Cmd {
	// An unmodified upstream binary rejects this option before it can add broad firewall rules.
	args = append([]string{"--solomast-managed-tun"}, args...)
	cmd := exec.CommandContext(ctx, filepath.Join(s.base, meshCoreName), args...) //nolint:gosec // G204: Only the protected installation and fixed switches are used.
	cmd.Dir = dir
	root := os.Getenv("SystemRoot")
	cmd.Env = []string{"HOME=" + dir, "TEMP=" + dir, "TMP=" + dir, "USERPROFILE=" + dir, "SystemRoot=" + root, "PATH=" + filepath.Join(root, "System32")}
	return cmd
}

// A service crash must not leave a privileged adapter running beyond its grant.
func bindCoreLifetime(child *os.Process) (func(), error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	release := func() { _ = windows.CloseHandle(job) }
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))) //nolint:gosec // G103: The Windows job API requires the native structure address and byte count.
	if err != nil {
		release()
		return nil, err
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(child.Pid)) //nolint:gosec // G115: The process ID was issued by Windows as a DWORD.
	if err != nil {
		release()
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(proc) }()
	if err = windows.AssignProcessToJobObject(job, proc); err != nil {
		release()
		return nil, err
	}
	return release, nil
}
