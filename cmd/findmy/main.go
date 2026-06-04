package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/oshahine/findmy-cli/internal/findmy"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "people":
		runPeople(os.Args[2:])
	case "person":
		runPerson(os.Args[2:])
	case "devices":
		runDevices(os.Args[2:])
	case "phone":
		runPhone(os.Args[2:])
	case "ring":
		runRing(os.Args[2:])
	case "alias":
		runAlias(os.Args[2:])
	case "daemon":
		runDaemon(os.Args[2:])
	case "mcp":
		runMCP()
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `findmy — query Apple's Find My from the command line via UI scraping.

USAGE
  findmy people [--json] [--keep]
  findmy person <name> [--json] [--zoom] [--keep]
  findmy devices [--json] [--keep]
  findmy phone <device|alias> [--keep]
  findmy ring <device|alias> [--confirm] [--keep]
  findmy alias [<name> <device>] [--delete <name>]
  findmy daemon [install|uninstall|start|stop|status]
  findmy mcp

FLAGS
  --json      output JSON instead of a human-readable table
  --zoom      click to fetch the precise street address (person only)
  --confirm   required for ring — actually plays the sound (default: dry-run)
  --keep      preserve debug screenshots in /tmp/findmy-cli/

DAEMON MODE (recommended)
  Run the daemon once, grant Screen Recording + Accessibility to the
  findmy binary, and all other callers (terminals, scripts, MCP clients)
  delegate to it without needing their own TCC grants.

    findmy daemon install          # install LaunchAgent + check TCC
    findmy daemon start &          # start manually (if not using install)
    findmy daemon status           # check if running
    findmy daemon stop             # stop the daemon
    findmy daemon uninstall        # remove LaunchAgent

MCP SERVER
  "findmy mcp" starts a Model Context Protocol server over stdio.
  Add it to Claude Desktop / Claude Code as an MCP server:
    {"command": "findmy", "args": ["mcp"]}
  If the daemon is running the MCP server itself needs no TCC grants.

RECOMMENDED SETUP
  Run "findmy-helper setup-check" to verify your environment.

  REQUIRED — TCC permissions
    Screen Recording  (for screencapture)
    Accessibility     (for synthesizing clicks / scrolls)
    Grant in System Settings → Privacy & Security, then fully restart
    the host process (TCC is read once at process start).

  OPTIMAL — Virtual display (zero visual disruption)
    The basic commands (people, person without --zoom, devices listing)
    only need to capture FindMy's window. If FindMy runs on a secondary
    display (a BetterDisplay virtual screen, or a hardware HDMI/USB-C
    dummy plug), captures happen invisibly — no flicker, no Space
    switching, no focus theft.
      brew install --cask betterdisplay
    Then move FindMy.app to the virtual display via the Window menu.

  OPTIMAL — Dedicated user session for ring / --zoom
    The "ring" command and the "--zoom" mode need to click inside
    FindMy. CGEvent clicks move the system cursor and steal keyboard
    focus, which interrupts whatever you are doing on your main
    session (typing, gaming, etc.). Running findmy-cli from a
    dedicated macOS user account (Fast User Switching) and exposing
    it remotely (HTTP/MCP over Tailscale, or plain SSH) keeps these
    interactions isolated from your primary workspace.

EXAMPLES
  findmy people --json
  findmy person "cedric.janssens@gmail.com" --zoom --json
  findmy devices
  findmy alias Christel "iPhone14PM Christel"   # register alias
  findmy phone Christel                         # rings via alias
  findmy ring "iPhone14PM Christel"            # dry-run, locates button
  findmy ring "iPhone14PM Christel" --confirm  # actually rings the device
  findmy daemon start &                        # start daemon once
  findmy mcp                                   # expose as MCP server`)
	os.Exit(2)
}

type runOpts struct {
	json    bool
	keep    bool
	zoom    bool
	confirm bool
}

// parseOpts splits args into known flags and positional args. Go's flag
// package stops at the first non-flag, but `findmy person Omar Shahine
// --json` puts the flag after positional args, so we pre-extract flags
// from anywhere in the slice.
func parseOpts(args []string) (runOpts, []string) {
	var o runOpts
	var positional []string
	for _, a := range args {
		switch a {
		case "--json", "-json":
			o.json = true
		case "--keep", "-keep":
			o.keep = true
		case "--zoom", "-zoom":
			o.zoom = true
		case "--confirm", "-confirm":
			o.confirm = true
		default:
			positional = append(positional, a)
		}
	}
	return o, positional
}

func tmpDir() string {
	d := "/tmp/findmy-cli"
	_ = os.MkdirAll(d, 0o755)
	return d
}

func runPeople(args []string) {
	opts, _ := parseOpts(args)

	var people []findmy.Person
	if findmy.DaemonRunning() {
		raw, err := findmy.CallDaemon("people", struct{}{})
		must(err)
		must(json.Unmarshal(raw, &people))
	} else {
		var err error
		people, err = findmy.FetchPeople(tmpDir(), opts.keep)
		must(err)
	}

	if opts.json {
		emitJSON(people)
		return
	}
	printPeople(people)
}

func runPerson(args []string) {
	opts, rest := parseOpts(args)
	if len(rest) == 0 {
		fmt.Fprintln(os.Stderr, "usage: findmy person <name> [--json] [--zoom]")
		os.Exit(2)
	}
	target := strings.Join(rest, " ")

	var person *findmy.Person
	if findmy.DaemonRunning() {
		raw, err := findmy.CallDaemon("person", map[string]any{
			"name": target,
			"zoom": opts.zoom,
		})
		must(err)
		must(json.Unmarshal(raw, &person))
	} else {
		var err error
		person, err = findmy.FetchPerson(target, opts.zoom, tmpDir(), opts.keep)
		must(err)
	}

	if opts.json {
		emitJSON(person)
		return
	}
	fmt.Printf("%s\n  %s", person.Name, person.Location)
	if person.Address != "" {
		fmt.Printf("\n  %s", person.Address)
	}
	if person.Staleness != "" {
		fmt.Printf("  (%s)", person.Staleness)
	}
	if person.Distance != "" {
		fmt.Printf("  [%s]", person.Distance)
	}
	fmt.Println()
}

func runDevices(args []string) {
	opts, _ := parseOpts(args)

	var devices []findmy.Device
	if findmy.DaemonRunning() {
		raw, err := findmy.CallDaemon("devices", struct{}{})
		must(err)
		must(json.Unmarshal(raw, &devices))
	} else {
		var err error
		devices, err = findmy.FetchDevices(tmpDir())
		must(err)
	}

	if opts.json {
		emitJSON(devices)
		return
	}
	if len(devices) == 0 {
		fmt.Println("(no devices found)")
		return
	}
	for _, d := range devices {
		fmt.Printf("%s", d.Name)
		if d.Location != "" {
			fmt.Printf("  %s", d.Location)
		}
		if d.Group != "" {
			fmt.Printf("  [%s]", d.Group)
		}
		fmt.Println()
	}
}

func runPhone(args []string) {
	opts, rest := parseOpts(args)
	if len(rest) == 0 {
		fmt.Fprintln(os.Stderr, "usage: findmy phone <device|alias>")
		os.Exit(2)
	}
	raw := strings.Join(rest, " ")
	resolved := findmy.ResolveAlias(raw)
	if resolved != raw {
		fmt.Fprintf(os.Stderr, "%s → %s\n", raw, resolved)
	}
	target := strings.ToLower(resolved)

	w, err := findmy.PrepareDevices()
	must(err)

	match, err := findmy.FindDeviceByScroll(w, target, tmpDir())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "Found: %s\n", match.Name)

	if err := findmy.RingDevice(w, match, tmpDir(), false); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Ringing %s...\n", match.Name)

	_ = findmy.SwitchTab(findmy.GetAppStrings().PeopleTab)
	findmy.RestoreUserSpace()
	_ = opts.keep
}

func runRing(args []string) {
	opts, rest := parseOpts(args)
	if len(rest) == 0 {
		fmt.Fprintln(os.Stderr, "usage: findmy ring <device|alias> [--confirm]")
		os.Exit(2)
	}
	raw := strings.Join(rest, " ")
	resolved := findmy.ResolveAlias(raw)
	if resolved != raw {
		fmt.Fprintf(os.Stderr, "%s → %s\n", raw, resolved)
	}
	target := strings.ToLower(resolved)

	if !opts.confirm {
		fmt.Fprintf(os.Stderr, "This will make the device play a loud sound.\nAdd --confirm to actually ring it.\n")
		fmt.Fprintf(os.Stderr, "Running in dry-run mode (will locate the button but not click it).\n\n")
	}

	w, err := findmy.PrepareDevices()
	must(err)

	match, err := findmy.FindDeviceByScroll(w, target, tmpDir())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "Found: %s\n", match.Name)

	dryRun := !opts.confirm
	if err := findmy.RingDevice(w, match, tmpDir(), dryRun); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if dryRun {
		fmt.Println("Dry-run complete. Add --confirm to ring.")
	} else {
		fmt.Printf("Ringing %s...\n", match.Name)
	}

	_ = findmy.SwitchTab(findmy.GetAppStrings().PeopleTab)
	findmy.RestoreUserSpace()
}

func runAlias(args []string) {
	_, rest := parseOpts(args)

	m := findmy.LoadAliases()

	for i, a := range rest {
		if a == "--delete" || a == "-delete" {
			if i+1 >= len(rest) {
				fmt.Fprintln(os.Stderr, "usage: findmy alias --delete <name>")
				os.Exit(2)
			}
			name := rest[i+1]
			key := strings.ToLower(name)
			found := false
			for k := range m {
				if strings.ToLower(k) == key {
					delete(m, k)
					found = true
				}
			}
			if !found {
				fmt.Fprintf(os.Stderr, "alias %q not found\n", name)
				os.Exit(1)
			}
			must(findmy.SaveAliases(m))
			fmt.Printf("deleted alias %q\n", name)
			return
		}
	}

	if len(rest) == 0 {
		if len(m) == 0 {
			fmt.Println("(no aliases)")
			return
		}
		for k, v := range m {
			fmt.Printf("  %s → %s\n", k, v)
		}
		return
	}

	if len(rest) < 2 {
		fmt.Fprintln(os.Stderr, "usage: findmy alias <name> <device>")
		os.Exit(2)
	}
	name := rest[0]
	device := strings.Join(rest[1:], " ")
	m[name] = device
	must(findmy.SaveAliases(m))
	fmt.Printf("%s → %s\n", name, device)
}

func runDaemon(args []string) {
	sub := "start"
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "start":
		must(findmy.StartDaemon())
	case "stop":
		must(findmy.StopDaemon())
		fmt.Println("daemon stopped")
	case "status":
		if findmy.DaemonRunning() {
			fmt.Printf("daemon running (socket: %s)\n", findmy.DaemonSocket())
		} else {
			fmt.Println("daemon not running")
			os.Exit(1)
		}
	case "install":
		runDaemonInstall()
	case "uninstall":
		runDaemonUninstall()
	default:
		fmt.Fprintf(os.Stderr, "usage: findmy daemon [start|stop|status|install|uninstall]\n")
		os.Exit(2)
	}
}

func runDaemonInstall() {
	// Resolve the real path of the findmy binary (follow symlinks so TCC
	// grants attach to the canonical executable, not a symlink wrapper).
	exe, err := os.Executable()
	must(err)
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}

	fmt.Println("Installing findmy daemon as a LaunchAgent...")

	result, err := findmy.InstallDaemon(exe)
	must(err)

	if result.Error != nil {
		fmt.Fprintf(os.Stderr, "install error: %s\n", *result.Error)
		os.Exit(1)
	}

	fmt.Printf("  Binary: %s\n", result.BinaryPath)
	fmt.Printf("  Plist:  %s\n", result.PlistPath)
	fmt.Printf("  Log:    /tmp/findmy-cli/daemon.log\n")

	if !result.Loaded {
		fmt.Println("\nDaemon installed but failed to start (see log above).")
		printTCCInstructions(result.BinaryPath)
		os.Exit(1)
	}
	fmt.Println("\nDaemon started successfully (auto-starts at login).")

	// Wait up to 8 s for the daemon socket to appear, then check TCC.
	fmt.Print("\nChecking TCC permissions (asking daemon)...")
	var perms *findmy.Permissions
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if findmy.DaemonRunning() {
			raw, e := findmy.CallDaemon("permissions", struct{}{})
			if e == nil {
				var p findmy.Permissions
				if json.Unmarshal(raw, &p) == nil {
					perms = &p
					break
				}
			}
		}
		time.Sleep(500 * time.Millisecond)
		fmt.Print(".")
	}
	fmt.Println()

	if perms == nil {
		fmt.Println("  (daemon did not respond — check /tmp/findmy-cli/daemon.log)")
		printTCCInstructions(result.BinaryPath)
		return
	}

	srIcon, axIcon := "✓", "✓"
	allOK := true
	if !perms.ScreenRecording {
		srIcon, allOK = "✗", false
	}
	if !perms.Accessibility {
		axIcon, allOK = "✗", false
	}
	fmt.Printf("  Screen Recording : %s\n", srIcon)
	fmt.Printf("  Accessibility    : %s\n", axIcon)

	if allOK {
		fmt.Println("\nAll permissions granted — daemon is fully operational.")
	} else {
		printTCCInstructions(result.BinaryPath)
	}
}

func runDaemonUninstall() {
	result, err := findmy.UninstallDaemon()
	must(err)
	if !result.OK && result.Error != nil {
		fmt.Fprintf(os.Stderr, "warning: %s\n", *result.Error)
	}
	fmt.Println("Daemon stopped and LaunchAgent removed.")
}

func printTCCInstructions(binaryPath string) {
	fmt.Printf(`
Grant permissions to: %s  (and findmy-helper in the same directory)

  Screen Recording
    System Settings → Privacy & Security → Screen Recording → +
    open "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture"

  Accessibility
    System Settings → Privacy & Security → Accessibility → +
    open "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"

After granting, restart the daemon so macOS re-reads TCC:
  findmy daemon stop && findmy daemon start &
`, binaryPath)
}

func runMCP() {
	must(findmy.ServeMCP())
}

// printPeople prints a human-readable people table to stdout.
func printPeople(people []findmy.Person) {
	if len(people) == 0 {
		fmt.Println("(no people found)")
		return
	}
	sort.SliceStable(people, func(i, j int) bool { return people[i].Name < people[j].Name })
	for _, p := range people {
		fmt.Printf("%s\n  %s", p.Name, p.Location)
		if p.Staleness != "" {
			fmt.Printf("  (%s)", p.Staleness)
		}
		if p.Distance != "" {
			fmt.Printf("  [%s]", p.Distance)
		}
		fmt.Println()
	}
}

func emitJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
