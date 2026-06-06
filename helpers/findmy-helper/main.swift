import AppKit
import CoreGraphics
import Foundation
import ScreenCaptureKit
import Vision

func die(_ msg: String, code: Int32 = 1) -> Never {
    FileHandle.standardError.write(Data((msg + "\n").utf8))
    exit(code)
}

func emit<T: Encodable>(_ value: T) {
    let enc = JSONEncoder()
    enc.outputFormatting = [.sortedKeys]
    guard let data = try? enc.encode(value) else { die("encode failed") }
    FileHandle.standardOutput.write(data)
    FileHandle.standardOutput.write(Data([0x0a]))
}

struct WindowInfo: Encodable {
    let pid: Int
    let windowID: Int
    let layer: Int
    let title: String
    let x: Int
    let y: Int
    let width: Int
    let height: Int
    let onScreen: Bool
}

func cmdWindow(_ args: [String]) {
    var owner: String?
    var i = 0
    while i < args.count {
        switch args[i] {
        case "--owner":
            i += 1
            owner = i < args.count ? args[i] : nil
        default: break
        }
        i += 1
    }
    guard let owner else { die("usage: findmy-helper window --owner <name>") }
    guard let arr = CGWindowListCopyWindowInfo([.optionAll], kCGNullWindowID) as? [[String: Any]] else { die("CGWindowListCopyWindowInfo failed") }
    var out: [WindowInfo] = []
    for w in arr {
        guard let name = w[kCGWindowOwnerName as String] as? String, name == owner else { continue }
        let layer = (w[kCGWindowLayer as String] as? Int) ?? 0
        let onScreen = (w[kCGWindowIsOnscreen as String] as? Bool) ?? false
        guard let bounds = w[kCGWindowBounds as String] as? [String: Any],
              let h = bounds["Height"] as? Int, let wd = bounds["Width"] as? Int,
              let x = bounds["X"] as? Int, let y = bounds["Y"] as? Int else { continue }
        out.append(WindowInfo(
            pid: (w[kCGWindowOwnerPID as String] as? Int) ?? 0,
            windowID: (w[kCGWindowNumber as String] as? Int) ?? 0,
            layer: layer,
            title: (w[kCGWindowName as String] as? String) ?? "",
            x: x, y: y, width: wd, height: h,
            onScreen: onScreen
        ))
    }
    emit(out)
}

struct TextLine: Encodable {
    let text: String
    let confidence: Double
    let x: Int
    let y: Int
    let width: Int
    let height: Int
}

func cmdOCR(_ args: [String]) {
    guard let path = args.first else { die("usage: findmy-helper ocr <image>") }
    let url = URL(fileURLWithPath: path)
    guard let img = NSImage(contentsOf: url),
          let cg = img.cgImage(forProposedRect: nil, context: nil, hints: nil) else { die("cannot load image: \(path)") }
    let req = VNRecognizeTextRequest()
    req.recognitionLevel = .accurate
    // Language correction mangles proper nouns ("Shahine" → "Sunshine"); names
    // come through cleaner with it off.
    req.usesLanguageCorrection = false
    // This fork targets non-English macOS locales. Without recognitionLanguages
    // Vision defaults to English only and mangles accented/localized text
    // ("Bièvres" → "blevres", "maintenant" → "malntenant"). Recognize in the
    // system's preferred languages, keeping English as a fallback for mixed UI
    // tokens, and intersect with what Vision actually supports.
    var langs = Locale.preferredLanguages
    if !langs.contains(where: { $0.lowercased().hasPrefix("en") }) {
        langs.append("en-US")
    }
    if let supported = try? req.supportedRecognitionLanguages() {
        let filtered = langs.filter { supported.contains($0) }
        if !filtered.isEmpty { langs = filtered }
    }
    req.recognitionLanguages = langs
    let handler = VNImageRequestHandler(cgImage: cg)
    do { try handler.perform([req]) } catch { die("vision failed: \(error)") }
    let h = Double(cg.height), w = Double(cg.width)
    var out: [TextLine] = []
    for obs in (req.results ?? []) {
        guard let cand = obs.topCandidates(1).first else { continue }
        let bb = obs.boundingBox
        out.append(TextLine(
            text: cand.string,
            confidence: Double(cand.confidence),
            x: Int(bb.minX * w),
            y: Int((1.0 - bb.maxY) * h),
            width: Int(bb.width * w),
            height: Int(bb.height * h)
        ))
    }
    emit(out)
}

func cmdClick(_ args: [String]) {
    guard args.count >= 2, let x = Double(args[0]), let y = Double(args[1]) else {
        die("usage: findmy-helper click <x> <y>")
    }
    let pt = CGPoint(x: x, y: y)
    let src = CGEventSource(stateID: .hidSystemState)
    let down = CGEvent(mouseEventSource: src, mouseType: .leftMouseDown, mouseCursorPosition: pt, mouseButton: .left)
    let up = CGEvent(mouseEventSource: src, mouseType: .leftMouseUp, mouseCursorPosition: pt, mouseButton: .left)
    down?.post(tap: .cghidEventTap)
    usleep(40_000)
    up?.post(tap: .cghidEventTap)
    print("{\"ok\":true}")
}

func cmdDrag(_ args: [String]) {
    guard args.count >= 4, let x1 = Double(args[0]), let y1 = Double(args[1]),
          let x2 = Double(args[2]), let y2 = Double(args[3]) else {
        die("usage: findmy-helper drag <x1> <y1> <x2> <y2>")
    }
    let src = CGEventSource(stateID: .hidSystemState)
    let from = CGPoint(x: x1, y: y1)
    let to = CGPoint(x: x2, y: y2)
    let steps = 10
    let dx = (x2 - x1) / Double(steps)
    let dy = (y2 - y1) / Double(steps)

    // Mouse down at start
    let down = CGEvent(mouseEventSource: src, mouseType: .leftMouseDown, mouseCursorPosition: from, mouseButton: .left)
    down?.post(tap: .cghidEventTap)
    usleep(50_000)

    // Drag in steps
    for i in 1...steps {
        let pt = CGPoint(x: x1 + dx * Double(i), y: y1 + dy * Double(i))
        let drag = CGEvent(mouseEventSource: src, mouseType: .leftMouseDragged, mouseCursorPosition: pt, mouseButton: .left)
        drag?.post(tap: .cghidEventTap)
        usleep(20_000)
    }

    // Mouse up at end
    let up = CGEvent(mouseEventSource: src, mouseType: .leftMouseUp, mouseCursorPosition: to, mouseButton: .left)
    up?.post(tap: .cghidEventTap)
    print("{\"ok\":true}")
}

func cmdScroll(_ args: [String]) {
    guard args.count >= 3, let x = Double(args[0]), let y = Double(args[1]), let dy = Int32(args[2]) else {
        die("usage: findmy-helper scroll <x> <y> <dy> (dy: negative=down, positive=up)")
    }
    let pt = CGPoint(x: x, y: y)
    let src = CGEventSource(stateID: .hidSystemState)

    // Move mouse to target position.
    let move = CGEvent(mouseEventSource: src, mouseType: .mouseMoved, mouseCursorPosition: pt, mouseButton: .left)
    move?.post(tap: .cghidEventTap)
    usleep(100_000)

    // Catalyst apps (like FindMy) need continuous gesture scroll, not discrete
    // scroll wheel. We simulate a trackpad scroll gesture with phase events.
    let pixelDy = Double(dy) * 30.0
    let steps = 5
    let stepDy = pixelDy / Double(steps)

    for i in 0..<steps {
        let scroll = CGEvent(scrollWheelEvent2Source: src, units: .pixel, wheelCount: 1, wheel1: Int32(stepDy), wheel2: 0, wheel3: 0)
        // Set scroll phase: 1=began, 2=changed, 4=ended
        if i == 0 {
            scroll?.setIntegerValueField(.scrollWheelEventScrollPhase, value: 1) // kCGScrollPhaseBegan
        } else if i == steps - 1 {
            scroll?.setIntegerValueField(.scrollWheelEventScrollPhase, value: 4) // kCGScrollPhaseEnded
        } else {
            scroll?.setIntegerValueField(.scrollWheelEventScrollPhase, value: 2) // kCGScrollPhaseChanged
        }
        scroll?.setIntegerValueField(.scrollWheelEventIsContinuous, value: 1)
        scroll?.post(tap: .cghidEventTap)
        usleep(20_000)
    }
    print("{\"ok\":true}")
}

struct Permissions: Encodable {
    let screenRecording: Bool
    let accessibility: Bool
}

// cmdPermissions reports whether this process holds the TCC grants needed to
// capture FindMy.app and synthesize clicks. CGPreflightScreenCaptureAccess()
// is unreliable for CLI binaries (TCC entries can be stale across rebuilds),
// so when it reports false we exercise the permission via SCShareableContent —
// the only definitive probe.
func cmdPermissions(_ args: [String]) {
    var screenRecording = CGPreflightScreenCaptureAccess()
    if !screenRecording {
        let sem = DispatchSemaphore(value: 0)
        SCShareableContent.getWithCompletionHandler { content, err in
            screenRecording = (content != nil && err == nil)
            sem.signal()
        }
        _ = sem.wait(timeout: .now() + 3.0)
    }
    let accessibility: Bool
    if #available(macOS 14.0, *) {
        accessibility = CGPreflightPostEventAccess()
    } else {
        accessibility = AXIsProcessTrusted()
    }
    emit(Permissions(screenRecording: screenRecording, accessibility: accessibility))
}

// SetupCheck reports both REQUIRED conditions (permissions) and OPTIMAL but
// optional conditions (virtual display, dedicated user session) along with
// human-readable recommendations explaining WHY each matters.
struct OptimalCondition: Encodable {
    let ok: Bool
    let detail: String
    let recommendation: String
}

struct SetupCheck: Encodable {
    let permissions: Permissions
    let optimal: [String: OptimalCondition]
}

// detectVirtualDisplay returns true when a secondary display is connected
// that is NOT the built-in / primary display — typically a BetterDisplay
// dummy display, a hardware HDMI/USB-C dummy plug, or a real external
// monitor that FindMy can live on without disturbing the main workspace.
func detectVirtualDisplay() -> (ok: Bool, detail: String) {
    var displayCount: UInt32 = 0
    CGGetActiveDisplayList(0, nil, &displayCount)
    if displayCount <= 1 {
        return (false, "only one display detected")
    }
    return (true, "\(displayCount) displays detected — FindMy can run on a non-primary one")
}

// detectDedicatedSession heuristically reports whether this helper appears
// to be running in a session OTHER than the primary user's interactive one.
// We compare the process owner to the console user (the one currently
// interacting at the physical keyboard/screen).
func detectDedicatedSession() -> (ok: Bool, detail: String) {
    let runningUser = NSUserName()
    // Use stat on /dev/console — its owner is the active console user.
    var st = stat()
    if stat("/dev/console", &st) == 0 {
        if let pw = getpwuid(st.st_uid), let name = pw.pointee.pw_name {
            let consoleName = String(cString: name)
            if consoleName != runningUser {
                return (true, "running as '\(runningUser)', console is '\(consoleName)'")
            }
            return (false, "running as the active console user '\(runningUser)' — clicks will share the cursor")
        }
    }
    return (false, "could not determine console user (running as '\(runningUser)')")
}

// cmdSetupCheck reports both required permissions AND optimal optional
// conditions for zero-disruption operation. The output is JSON for parsing
// and the CLI's --help embeds the recommendations.
func cmdSetupCheck(_ args: [String]) {
    // Required: permissions
    var screenRecording = CGPreflightScreenCaptureAccess()
    if !screenRecording {
        let sem = DispatchSemaphore(value: 0)
        SCShareableContent.getWithCompletionHandler { content, err in
            screenRecording = (content != nil && err == nil)
            sem.signal()
        }
        _ = sem.wait(timeout: .now() + 3.0)
    }
    let accessibility: Bool
    if #available(macOS 14.0, *) {
        accessibility = CGPreflightPostEventAccess()
    } else {
        accessibility = AXIsProcessTrusted()
    }

    // Optimal: virtual display
    let (vdOk, vdDetail) = detectVirtualDisplay()
    let vdRec = """
        Run FindMy on a non-primary display (BetterDisplay virtual screen, or a hardware HDMI/USB-C dummy plug). \
        screencapture -l works across displays, so basic queries (people, person, devices) become invisible — \
        no flicker, no Space switching. Install BetterDisplay: brew install --cask betterdisplay
        """

    // Optimal: dedicated session
    let (dsOk, dsDetail) = detectDedicatedSession()
    let dsRec = """
        Run findmy-cli from a dedicated macOS user session via Fast User Switching, exposed remotely (HTTP/MCP \
        over Tailscale or SSH). CGEvent clicks needed by `ring` and `--zoom` move the system cursor and steal \
        keyboard focus; isolating them in a separate session avoids interrupting your main work (coding, gaming).
        """

    let result = SetupCheck(
        permissions: Permissions(screenRecording: screenRecording, accessibility: accessibility),
        optimal: [
            "virtualDisplay": OptimalCondition(ok: vdOk, detail: vdDetail, recommendation: vdRec),
            "dedicatedSession": OptimalCondition(ok: dsOk, detail: dsDetail, recommendation: dsRec)
        ]
    )
    emit(result)
}

// MARK: - Daemon install/uninstall

struct ProcessOutput {
    let status: Int32
    let out: String
    let err: String
}

func shell(_ path: String, _ args: [String]) -> ProcessOutput {
    let p = Process()
    p.executableURL = URL(fileURLWithPath: path)
    p.arguments = args
    let oPipe = Pipe(), ePipe = Pipe()
    p.standardOutput = oPipe
    p.standardError = ePipe
    do { try p.run(); p.waitUntilExit() } catch {
        return ProcessOutput(status: -1, out: "", err: error.localizedDescription)
    }
    let o = String(data: oPipe.fileHandleForReading.readDataToEndOfFile(), encoding: .utf8) ?? ""
    let e = String(data: ePipe.fileHandleForReading.readDataToEndOfFile(), encoding: .utf8) ?? ""
    return ProcessOutput(status: p.terminationStatus, out: o, err: e)
}

// Locate the findmy binary alongside this helper, in standard install paths, or via PATH.
func findFindMyBinary() -> String {
    let exe = CommandLine.arguments[0]
    let dir = (exe as NSString).deletingLastPathComponent
    let sib = (dir as NSString).appendingPathComponent("findmy")
    if FileManager.default.fileExists(atPath: sib) { return sib }
    for prefix in ["/usr/local/bin", "/opt/homebrew/bin"] {
        let p = "\(prefix)/findmy"
        if FileManager.default.fileExists(atPath: p) { return p }
    }
    let envPath = ProcessInfo.processInfo.environment["PATH"] ?? ""
    for d in envPath.split(separator: ":") {
        let p = "\(d)/findmy"
        if FileManager.default.fileExists(atPath: p) { return p }
    }
    return ""
}

struct DaemonInstallResult: Encodable {
    let binaryPath: String
    let plistPath: String
    let installed: Bool
    let loaded: Bool
    let error: String?
}

// cmdDaemonInstall writes a LaunchAgent plist for findmy-daemon and loads it
// via `launchctl bootstrap`. After this call the daemon auto-starts at login.
// The binary must later be granted Screen Recording + Accessibility in
// System Settings → Privacy & Security.
func cmdDaemonInstall(_ args: [String]) {
    var binaryPath = ""
    var i = 0
    while i < args.count {
        if args[i] == "--binary", i + 1 < args.count {
            binaryPath = args[i + 1]; i += 2; continue
        }
        i += 1
    }
    if binaryPath.isEmpty { binaryPath = findFindMyBinary() }

    guard !binaryPath.isEmpty else {
        emit(DaemonInstallResult(binaryPath: "", plistPath: "", installed: false, loaded: false,
            error: "findmy binary not found alongside findmy-helper or in PATH"))
        return
    }

    let home = NSHomeDirectory()
    let laDir = "\(home)/Library/LaunchAgents"
    let plistPath = "\(laDir)/com.findmy.daemon.plist"

    // Derive config + tmp from the binary location without hardcoding the mount:
    // <root>/Apps/findmy/bin/findmy  ->  config = <root>/Apps/findmy/config
    //                                    tmp    = <root>/tmp/findmy
    let binDir = (binaryPath as NSString).deletingLastPathComponent          // .../bin
    let appDir = (binDir as NSString).deletingLastPathComponent              // .../findmy
    let configDir = "\(appDir)/config"
    let diskRoot = ((appDir as NSString).deletingLastPathComponent as NSString).deletingLastPathComponent // <root>
    let tmpDir = "\(diskRoot)/tmp/findmy"
    let logPath = "\(configDir)/daemon.log"

    try? FileManager.default.createDirectory(atPath: laDir, withIntermediateDirectories: true)
    do {
        try FileManager.default.createDirectory(atPath: configDir, withIntermediateDirectories: true)
        try FileManager.default.createDirectory(atPath: tmpDir, withIntermediateDirectories: true)
    } catch {
        emit(DaemonInstallResult(binaryPath: binaryPath, plistPath: plistPath, installed: false, loaded: false,
            error: "cannot create config/tmp dirs from binary path \(binaryPath) (configDir=\(configDir)); pass --binary with the installed <root>/Apps/findmy/bin path: \(error.localizedDescription)"))
        return
    }

    // PATH still includes Homebrew (betterdisplaycli etc.); findmy finds its helper
    // as a sibling. FINDMY_CONFIG/FINDMY_TMP make the daemon deterministic.
    let envPath = "/usr/local/bin:/opt/homebrew/bin:/usr/bin:/bin"
    let pdict: [String: Any] = [
        "Label": "com.findmy.daemon",
        "ProgramArguments": [binaryPath, "daemon", "start"],
        "RunAtLoad": true,
        // Restart only on crash (non-zero exit). A clean `findmy daemon stop`
        // exits 0 and must stay stopped — plain KeepAlive=true would respawn it
        // immediately, making `daemon stop` a no-op.
        "KeepAlive": ["SuccessfulExit": false],
        "StandardOutPath": logPath,
        "StandardErrorPath": logPath,
        "EnvironmentVariables": [
            "HOME": home, "PATH": envPath,
            "FINDMY_CONFIG": configDir, "FINDMY_TMP": tmpDir
        ]
    ]
    guard let data = try? PropertyListSerialization.data(fromPropertyList: pdict, format: .xml, options: 0) else {
        emit(DaemonInstallResult(binaryPath: binaryPath, plistPath: plistPath, installed: false, loaded: false,
            error: "PropertyListSerialization failed"))
        return
    }
    do {
        try data.write(to: URL(fileURLWithPath: plistPath), options: .atomic)
    } catch {
        emit(DaemonInstallResult(binaryPath: binaryPath, plistPath: plistPath, installed: false, loaded: false,
            error: "write plist: \(error.localizedDescription)"))
        return
    }

    let uid = getuid()
    let domain = "gui/\(uid)"
    let label = "com.findmy.daemon"

    // bootstrap no-ops on an already-loaded service, so a re-install (e.g. after
    // an upgrade that changed the binary path) would silently keep running the
    // OLD plist. Boot it out first, reliably, before loading the new plist.
    _ = bootoutUntilGone(domain, label)

    let r = bootstrapUntilLoaded(domain, plistPath, label)
    // Judge by the actual end state, not launchctl's version-dependent exit code.
    let loaded = launchdLoaded(domain, label)
    let errMsg: String? = loaded ? nil
        : (r.err.isEmpty ? "launchctl bootstrap exited \(r.status)" : r.err.trimmingCharacters(in: .whitespacesAndNewlines))
    emit(DaemonInstallResult(binaryPath: binaryPath, plistPath: plistPath, installed: true, loaded: loaded, error: errMsg))
}

// launchdLoaded reports whether a service is registered in the given domain.
// `launchctl print <domain>/<label>` exits 0 when loaded, non-zero otherwise —
// a reliable check across macOS versions, unlike bootstrap/bootout exit codes.
func launchdLoaded(_ domain: String, _ label: String) -> Bool {
    return shell("/bin/launchctl", ["print", "\(domain)/\(label)"]).status == 0
}

// bootoutUntilGone unloads the service, retrying to ride out launchd's transient
// "Input/output error" while a job is mid-teardown. It trusts the printed state,
// not bootout's exit code. Returns true once the service is gone.
@discardableResult
func bootoutUntilGone(_ domain: String, _ label: String) -> Bool {
    for _ in 0..<15 {
        if !launchdLoaded(domain, label) { return true }
        _ = shell("/bin/launchctl", ["bootout", "\(domain)/\(label)"])
        Thread.sleep(forTimeInterval: 0.2)
    }
    return !launchdLoaded(domain, label)
}

// bootstrapUntilLoaded loads the plist, retrying to ride out the same transient
// races. Returns the last launchctl result (for its stderr on failure).
func bootstrapUntilLoaded(_ domain: String, _ plistPath: String, _ label: String) -> ProcessOutput {
    var last = ProcessOutput(status: -1, out: "", err: "")
    for _ in 0..<10 {
        last = shell("/bin/launchctl", ["bootstrap", domain, plistPath])
        if launchdLoaded(domain, label) { return last }
        Thread.sleep(forTimeInterval: 0.2)
    }
    return last
}

struct DaemonUninstallResult: Encodable {
    let ok: Bool
    let error: String?
}

func cmdDaemonUninstall(_ args: [String]) {
    let home = NSHomeDirectory()
    let plistPath = "\(home)/Library/LaunchAgents/com.findmy.daemon.plist"
    let uid = getuid()
    let domain = "gui/\(uid)"
    let label = "com.findmy.daemon"

    // Reliably unload (retries past launchd's transient EIO), then remove the
    // plist. Judged by end state, so it's idempotent on an already-absent daemon.
    let gone = bootoutUntilGone(domain, label)
    try? FileManager.default.removeItem(atPath: plistPath)

    let ok = gone
    let errMsg: String? = ok ? nil : "service still loaded after bootout"
    emit(DaemonUninstallResult(ok: ok, error: errMsg))
}

// MARK: - Entry point

let args = Array(CommandLine.arguments.dropFirst())
guard let sub = args.first else {
    die("usage: findmy-helper {window|ocr|click|scroll|drag|permissions|setup-check|daemon-install|daemon-uninstall} ...")
}
let rest = Array(args.dropFirst())
switch sub {
case "window":           cmdWindow(rest)
case "ocr":              cmdOCR(rest)
case "click":            cmdClick(rest)
case "drag":             cmdDrag(rest)
case "scroll":           cmdScroll(rest)
case "permissions":      cmdPermissions(rest)
case "setup-check":      cmdSetupCheck(rest)
case "daemon-install":   cmdDaemonInstall(rest)
case "daemon-uninstall": cmdDaemonUninstall(rest)
default: die("unknown subcommand: \(sub)")
}
