package findmy

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func daemonDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "findmy-cli")
}

// DaemonSocket returns the Unix socket path used by the daemon.
func DaemonSocket() string {
	return filepath.Join(daemonDir(), "daemon.sock")
}

func daemonPIDPath() string {
	return filepath.Join(daemonDir(), "daemon.pid")
}

// daemonRPC is the wire format for requests and responses over the socket.
type daemonRPC struct {
	ID     int             `json:"id"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// daemonMu serialises FindMy UI automation — only one operation at a time.
var daemonMu sync.Mutex

// StartDaemon starts the daemon server in the foreground. It blocks until
// the process receives SIGTERM/SIGINT or the listener is closed.
// Grant Screen Recording + Accessibility to this binary; all callers
// (CLI, MCP server, scripts) then delegate here instead of needing
// their own TCC grants.
func StartDaemon() error {
	dir := daemonDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}

	sockPath := DaemonSocket()
	os.Remove(sockPath)

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return fmt.Errorf("listen %s: %w", sockPath, err)
	}
	os.Chmod(sockPath, 0o600)

	pidData := strconv.Itoa(os.Getpid())
	os.WriteFile(daemonPIDPath(), []byte(pidData), 0o600)

	defer func() {
		ln.Close()
		os.Remove(sockPath)
		os.Remove(daemonPIDPath())
	}()

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sigs
		ln.Close()
	}()

	fmt.Fprintf(os.Stderr, "findmy daemon listening on %s (pid %s)\n", sockPath, pidData)

	for {
		conn, err := ln.Accept()
		if err != nil {
			return nil // closed by signal
		}
		go serveDaemonConn(conn)
	}
}

// StopDaemon sends SIGTERM to the running daemon.
func StopDaemon() error {
	data, err := os.ReadFile(daemonPIDPath())
	if err != nil {
		return fmt.Errorf("daemon not running (no PID file)")
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return fmt.Errorf("invalid PID file")
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("process not found: %w", err)
	}
	return proc.Signal(syscall.SIGTERM)
}

// DaemonRunning returns true if the daemon is alive and its socket is reachable.
func DaemonRunning() bool {
	data, err := os.ReadFile(daemonPIDPath())
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// signal(0) checks process liveness without delivering a signal
	return proc.Signal(syscall.Signal(0)) == nil
}

func serveDaemonConn(conn net.Conn) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(90 * time.Second))

	dec := json.NewDecoder(conn)
	enc := json.NewEncoder(conn)

	var req daemonRPC
	if err := dec.Decode(&req); err != nil {
		return
	}
	enc.Encode(dispatchDaemon(req))
}

func dispatchDaemon(req daemonRPC) daemonRPC {
	const tmp = "/tmp/findmy-cli"
	os.MkdirAll(tmp, 0o755)

	daemonMu.Lock()
	defer daemonMu.Unlock()

	switch req.Method {
	case "ping":
		b, _ := json.Marshal("pong")
		return daemonRPC{ID: req.ID, Result: b}

	case "permissions":
		perms, err := CheckPermissions()
		if err != nil {
			return daemonRPC{ID: req.ID, Error: err.Error()}
		}
		b, _ := json.Marshal(perms)
		return daemonRPC{ID: req.ID, Result: b}

	case "people":
		people, err := FetchPeople(tmp, false)
		if err != nil {
			return daemonRPC{ID: req.ID, Error: err.Error()}
		}
		b, _ := json.Marshal(people)
		return daemonRPC{ID: req.ID, Result: b}

	case "person":
		var params struct {
			Name string `json:"name"`
			Zoom bool   `json:"zoom"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return daemonRPC{ID: req.ID, Error: "bad params: " + err.Error()}
		}
		p, err := FetchPerson(params.Name, params.Zoom, tmp, false)
		if err != nil {
			return daemonRPC{ID: req.ID, Error: err.Error()}
		}
		b, _ := json.Marshal(p)
		return daemonRPC{ID: req.ID, Result: b}

	case "devices":
		devices, err := FetchDevices(tmp)
		if err != nil {
			return daemonRPC{ID: req.ID, Error: err.Error()}
		}
		b, _ := json.Marshal(devices)
		return daemonRPC{ID: req.ID, Result: b}

	default:
		return daemonRPC{ID: req.ID, Error: "unknown method: " + req.Method}
	}
}

// DaemonInstallResult is returned by InstallDaemon.
type DaemonInstallResult struct {
	BinaryPath string  `json:"binaryPath"`
	PlistPath  string  `json:"plistPath"`
	Installed  bool    `json:"installed"`
	Loaded     bool    `json:"loaded"`
	Error      *string `json:"error"`
}

// InstallDaemon installs the findmy daemon as a macOS LaunchAgent for
// auto-start at login. binaryPath is the absolute path of the findmy
// binary to register; pass "" to let the helper locate it automatically.
// After installation the daemon needs Screen Recording + Accessibility
// granted in System Settings → Privacy & Security.
func InstallDaemon(binaryPath string) (*DaemonInstallResult, error) {
	args := []string{"daemon-install"}
	if binaryPath != "" {
		args = append(args, "--binary", binaryPath)
	}
	out, err := runHelper(args...)
	if err != nil {
		return nil, fmt.Errorf("findmy-helper daemon-install: %w", err)
	}
	var result DaemonInstallResult
	if err := json.Unmarshal(out, &result); err != nil {
		return nil, fmt.Errorf("parse daemon-install result: %w", err)
	}
	return &result, nil
}

// DaemonUninstallResult is returned by UninstallDaemon.
type DaemonUninstallResult struct {
	OK    bool    `json:"ok"`
	Error *string `json:"error"`
}

// UninstallDaemon removes the LaunchAgent plist and stops the daemon.
func UninstallDaemon() (*DaemonUninstallResult, error) {
	out, err := runHelper("daemon-uninstall")
	if err != nil {
		return nil, fmt.Errorf("findmy-helper daemon-uninstall: %w", err)
	}
	var result DaemonUninstallResult
	if err := json.Unmarshal(out, &result); err != nil {
		return nil, fmt.Errorf("parse daemon-uninstall result: %w", err)
	}
	return &result, nil
}

// CallDaemon sends a single request to the daemon and returns the raw result.
func CallDaemon(method string, params any) (json.RawMessage, error) {
	paramsB, _ := json.Marshal(params)
	req := daemonRPC{ID: 1, Method: method, Params: paramsB}

	conn, err := net.DialTimeout("unix", DaemonSocket(), 2*time.Second)
	if err != nil {
		return nil, fmt.Errorf("daemon not reachable: %w", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(90 * time.Second))

	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return nil, err
	}
	var resp daemonRPC
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return nil, err
	}
	if resp.Error != "" {
		return nil, fmt.Errorf("%s", resp.Error)
	}
	return resp.Result, nil
}
