# Migration findmy-cli → findmy sur Disque2 — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Déplacer source, runtime, config et scratch de findmy hors de Disque 1 vers l'arbo Disque2 (Projets/Apps/Infra/tmp), renommer le projet `findmy-cli` → `findmy`, sans casser les autorisations TCC ni le daemon.

**Architecture:** Phase 1 = modifications de code + renommage *en place* dans le repo actuel (branche `migrate/disque2-findmy`), prouvées par `go build`/`go vet`/`go test`. Phase 2 = provisioning Infra (Go standalone, symlinks BetterDisplay). Phase 3 = migration filesystem (move repo → Projets, build → Apps, swap daemon). Phase 4 = TCC re-grant, exclusions backup, reboot de validation, nettoyage.

**Tech Stack:** Go 1.22+ (build via Go standalone go.dev dans Infra), Swift (`swiftc`, frameworks système), launchd LaunchAgent, codesign (identité stable `findmy-cli-signing`), APFS/Disque2.

**Pré-requis :** être sur la branche `migrate/disque2-findmy` (déjà créée). Tout le travail de code se fait dans `/Users/homardjanssens/.findmy-cli` AVANT le déplacement physique.

---

## Phase 1 — Code & renommage (en place, repo actuel)

### Task 1: Helpers de chemins centralisés (`ConfigDir`, `TmpDir`)

**Files:**
- Create: `internal/findmy/paths.go`
- Test: `internal/findmy/paths_test.go`

- [ ] **Step 1: Write the failing test**

`internal/findmy/paths_test.go` :
```go
package findmy

import (
	"path/filepath"
	"testing"
)

func TestConfigDirHonorsEnv(t *testing.T) {
	t.Setenv("FINDMY_CONFIG", "/tmp/cfg-xyz")
	if got := ConfigDir(); got != "/tmp/cfg-xyz" {
		t.Fatalf("ConfigDir() = %q, want /tmp/cfg-xyz", got)
	}
}

func TestTmpDirHonorsEnv(t *testing.T) {
	dir := t.TempDir()
	want := filepath.Join(dir, "scratch")
	t.Setenv("FINDMY_TMP", want)
	if got := TmpDir(); got != want {
		t.Fatalf("TmpDir() = %q, want %q", got, want)
	}
}

func TestTmpDirDefaultIsCreated(t *testing.T) {
	t.Setenv("FINDMY_TMP", "")
	if got := TmpDir(); got == "" {
		t.Fatal("TmpDir() returned empty default")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/findmy/ -run 'TestConfigDir|TestTmpDir' -v`
Expected: FAIL — `undefined: ConfigDir` / `undefined: TmpDir`.

- [ ] **Step 3: Write minimal implementation**

`internal/findmy/paths.go` :
```go
package findmy

import (
	"os"
	"path/filepath"
)

// ConfigDir is where findmy keeps its config, unix socket, pid and daemon log.
// In the deployed layout this is Apps/findmy/config, derived as "../config"
// relative to the binary (Apps/findmy/bin/findmy). Override with FINDMY_CONFIG.
// The daemon plist sets FINDMY_CONFIG explicitly so the daemon and CLI always
// agree on the socket path regardless of how either is launched.
func ConfigDir() string {
	if env := os.Getenv("FINDMY_CONFIG"); env != "" {
		return env
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "..", "config")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "findmy")
}

// TmpDir is scratch space (OCR screenshots, benchmarks). Override with FINDMY_TMP.
// Defaults to the OS temp dir so tests and ad-hoc runs stay portable; the daemon
// plist sets FINDMY_TMP to <DisqueRoot>/tmp/findmy explicitly. Always created.
func TmpDir() string {
	d := os.Getenv("FINDMY_TMP")
	if d == "" {
		d = filepath.Join(os.TempDir(), "findmy")
	}
	_ = os.MkdirAll(d, 0o755)
	return d
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/findmy/ -run 'TestConfigDir|TestTmpDir' -v`
Expected: PASS (3 tests).

- [ ] **Step 5: Commit**

```bash
git add internal/findmy/paths.go internal/findmy/paths_test.go
git commit -m "feat(paths): central ConfigDir/TmpDir helpers (env-overridable)"
```

---

### Task 2: Rebrancher daemon/aliases/mcp/main sur les helpers

**Files:**
- Modify: `internal/findmy/daemon.go:18-21` (daemonDir), `internal/findmy/daemon.go:165-166` (const tmp)
- Modify: `internal/findmy/aliases.go:10-13` (aliasPath)
- Modify: `internal/findmy/mcp.go:140-141` (const tmp)
- Modify: `cmd/findmy/main.go:152-156` (tmpDir), `:61` (help), `:403`, `:433` (log path msgs)

- [ ] **Step 1: daemonDir → ConfigDir**

`internal/findmy/daemon.go`, remplacer :
```go
func daemonDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "findmy-cli")
}
```
par :
```go
func daemonDir() string {
	return ConfigDir()
}
```

- [ ] **Step 2: daemon.go const tmp → TmpDir()**

`internal/findmy/daemon.go:165-166`, remplacer :
```go
	const tmp = "/tmp/findmy-cli"
	os.MkdirAll(tmp, 0o755)
```
par :
```go
	tmp := TmpDir()
```

- [ ] **Step 3: aliasPath → ConfigDir**

`internal/findmy/aliases.go`, remplacer :
```go
func aliasPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "findmy-cli", "aliases.json")
}
```
par :
```go
func aliasPath() string {
	return filepath.Join(ConfigDir(), "aliases.json")
}
```

- [ ] **Step 4: mcp.go const tmp → TmpDir()**

`internal/findmy/mcp.go:140-141`, remplacer :
```go
	const tmp = "/tmp/findmy-cli"
	os.MkdirAll(tmp, 0o755)
```
par :
```go
	tmp := TmpDir()
```

- [ ] **Step 5: main.go tmpDir → findmy.TmpDir + messages log**

`cmd/findmy/main.go`, remplacer la fonction `tmpDir()` :
```go
func tmpDir() string {
	d := "/tmp/findmy-cli"
	_ = os.MkdirAll(d, 0o755)
	return d
}
```
par :
```go
func tmpDir() string {
	return findmy.TmpDir()
}
```
Remplacer la ligne d'aide `:61` :
```go
  --keep      preserve debug screenshots in /tmp/findmy-cli/
```
par :
```go
  --keep      preserve debug screenshots in the scratch dir ($FINDMY_TMP)
```
Remplacer `:403` :
```go
	fmt.Printf("  Log:    /tmp/findmy-cli/daemon.log\n")
```
par :
```go
	fmt.Printf("  Log:    %s/daemon.log\n", findmy.ConfigDir())
```
Remplacer `:433` :
```go
		fmt.Println("  (daemon did not respond — check /tmp/findmy-cli/daemon.log)")
```
par :
```go
		fmt.Printf("  (daemon did not respond — check %s/daemon.log)\n", findmy.ConfigDir())
```

- [ ] **Step 6: Vérifier compilation + imports inutilisés**

Run: `go build ./... && go vet ./...`
Expected: build OK. Si `os` ou `path/filepath` deviennent inutilisés dans `daemon.go`/`aliases.go`, supprimer l'import correspondant signalé par le compilateur, puis relancer.

- [ ] **Step 7: Tests verts**

Run: `go test ./...`
Expected: PASS (paths + pipeline + parse).

- [ ] **Step 8: Commit**

```bash
git add internal/findmy/daemon.go internal/findmy/aliases.go internal/findmy/mcp.go cmd/findmy/main.go
git commit -m "refactor: route config/tmp through ConfigDir/TmpDir helpers"
```

---

### Task 3: Swift helper — label, chemins et env du plist

**Files:**
- Modify: `helpers/findmy-helper/main.swift:391-412` (install), `:482` (uninstall), `:394-397` (tmp/log)

- [ ] **Step 1: Dériver config/tmp depuis le binaire et renommer le label**

Dans `cmdDaemonInstall`, remplacer le bloc :
```swift
    let home = NSHomeDirectory()
    let laDir = "\(home)/Library/LaunchAgents"
    let plistPath = "\(laDir)/com.findmy-cli.daemon.plist"
    let logPath = "/tmp/findmy-cli/daemon.log"

    try? FileManager.default.createDirectory(atPath: laDir, withIntermediateDirectories: true)
    try? FileManager.default.createDirectory(atPath: "/tmp/findmy-cli", withIntermediateDirectories: true)

    // Build PATH that includes Homebrew so the daemon can find findmy-helper
    let envPath = "/usr/local/bin:/opt/homebrew/bin:/usr/bin:/bin"
    let pdict: [String: Any] = [
        "Label": "com.findmy-cli.daemon",
        "ProgramArguments": [binaryPath, "daemon", "start"],
        "RunAtLoad": true,
        // Restart only on crash (non-zero exit). A clean `findmy daemon stop`
        // exits 0 and must stay stopped — plain KeepAlive=true would respawn it
        // immediately, making `daemon stop` a no-op.
        "KeepAlive": ["SuccessfulExit": false],
        "StandardOutPath": logPath,
        "StandardErrorPath": logPath,
        "EnvironmentVariables": ["HOME": home, "PATH": envPath]
    ]
```
par :
```swift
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
    try? FileManager.default.createDirectory(atPath: configDir, withIntermediateDirectories: true)
    try? FileManager.default.createDirectory(atPath: tmpDir, withIntermediateDirectories: true)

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
```

- [ ] **Step 2: Renommer le label aux 3 autres occurrences**

Remplacer dans `cmdDaemonInstall` :
```swift
    let label = "com.findmy-cli.daemon"
```
par :
```swift
    let label = "com.findmy.daemon"
```
Et dans `cmdDaemonUninstall`, remplacer :
```swift
    let plistPath = "\(home)/Library/LaunchAgents/com.findmy-cli.daemon.plist"
```
```swift
    let label = "com.findmy-cli.daemon"
```
par :
```swift
    let plistPath = "\(home)/Library/LaunchAgents/com.findmy.daemon.plist"
```
```swift
    let label = "com.findmy.daemon"
```

- [ ] **Step 3: Compiler le helper**

Run: `swiftc -O -o /tmp/findmy-helper-check helpers/findmy-helper/main.swift && echo OK`
Expected: `OK` (compilation sans erreur). Supprimer ensuite : `rm -f /tmp/findmy-helper-check`.

- [ ] **Step 4: Commit**

```bash
git add helpers/findmy-helper/main.swift
git commit -m "feat(daemon): label com.findmy.daemon, config/tmp under app dir on Disque2"
```

---

### Task 4: Renommer le module Go

**Files:**
- Modify: `go.mod:1`
- Modify: `cmd/findmy/main.go:12`

- [ ] **Step 1: Module path**

`go.mod`, remplacer :
```
module github.com/oshahine/findmy-cli
```
par :
```
module github.com/cedricjanssens/findmy
```

- [ ] **Step 2: Import path**

`cmd/findmy/main.go:12`, remplacer :
```go
	"github.com/oshahine/findmy-cli/internal/findmy"
```
par :
```go
	"github.com/cedricjanssens/findmy/internal/findmy"
```

- [ ] **Step 3: Vérifier qu'aucune autre référence ne subsiste**

Run: `grep -rn "oshahine/findmy-cli" --include='*.go' . | grep -v openclaw/`
Expected: aucune sortie.

- [ ] **Step 4: Build + test**

Run: `go build ./... && go test ./...`
Expected: build OK, tests PASS.

- [ ] **Step 5: Commit**

```bash
git add go.mod cmd/findmy/main.go
git commit -m "refactor: rename module to github.com/cedricjanssens/findmy"
```

---

### Task 5: Makefile — install→Apps, GOROOT→Infra/go, identifiant codesign

**Files:**
- Modify: `Makefile:15` (identifiant), `:70-71` (install)

- [ ] **Step 1: Identifiant codesign com.findmy.***

`Makefile`, dans `define codesign_stable`, remplacer :
```make
		codesign -f -s "$(CODESIGN_ID)" -i com.findmy-cli.$(notdir $(1)) "$(1)" \
```
par :
```make
		codesign -f -s "$(CODESIGN_ID)" -i com.findmy.$(notdir $(1)) "$(1)" \
```
*(Note : `CODESIGN_ID ?= findmy-cli-signing` reste inchangé — c'est le nom du certificat dans le keychain, indépendant de l'identifiant de bundle. Le renommer imposerait de recréer le cert pour zéro gain ; la DR TCC utilise le hash du cert leaf + l'identifiant `com.findmy.*`.)*

- [ ] **Step 2: Go depuis Infra (fallback PATH si absent)**

`Makefile`, juste après la ligne `GO_BIN := $(BIN)/findmy`, ajouter :
```make

# Build toolchain: prefer the standalone Go in Infra (own upgrade path, off the
# boot disk); fall back to whatever `go` is on PATH if it isn't installed yet.
GOROOT_INFRA := /Volumes/Disque2/Infra/go/current
GO := $(shell test -x $(GOROOT_INFRA)/bin/go && echo $(GOROOT_INFRA)/bin/go || command -v go)
```
Puis dans la recette `$(GO_BIN)`, remplacer :
```make
	go build -o $@ ./cmd/findmy
```
par :
```make
	$(GO) build -o $@ ./cmd/findmy
```

- [ ] **Step 3: install → Apps/findmy/bin**

`Makefile`, remplacer la cible install :
```make
install: build $(FACE_BIN) face-detect-model
	cp $(GO_BIN) $(HELPER_BIN) $(FACE_BIN) /usr/local/bin/
```
par :
```make
# Install destination on Disque2 (override with APPS_DIR=... if needed).
APPS_DIR ?= /Volumes/Disque2/Apps/findmy/bin

install: build
	@mkdir -p "$(APPS_DIR)"
	cp $(GO_BIN) $(HELPER_BIN) "$(APPS_DIR)/"
	@echo "Installed findmy + findmy-helper to $(APPS_DIR)"
```
*(face-detect retiré de `install` : il a migré dans son repo standalone. Ses cibles `face-detect-*` restent disponibles séparément.)*

- [ ] **Step 4: Vérifier le Makefile**

Run: `make -n install`
Expected: les commandes affichées ciblent `/Volumes/Disque2/Apps/findmy/bin` et utilisent `$(GO)` (pas d'erreur de parsing).

- [ ] **Step 5: Commit**

```bash
git add Makefile
git commit -m "build: install to Disque2 Apps, Go from Infra, codesign id com.findmy.*"
```

---

### Task 6: Scripts & docs — paramétrer tmp et renommer

**Files:**
- Modify: `scripts/ring-benchmark.sh:10`, `scripts/ring-benchmark2.sh:6` (RESULTS_DIR), occurrences `/tmp/findmy-cli` dans ces scripts
- Modify: `CLAUDE.md` (références `/tmp/findmy-cli`, `findmy-cli`), `README*.md`

- [ ] **Step 1: Paramétrer RESULTS_DIR via FINDMY_TMP**

`scripts/ring-benchmark.sh`, remplacer :
```bash
RESULTS_DIR="/tmp/findmy-cli/benchmark"
```
par :
```bash
RESULTS_DIR="${FINDMY_TMP:-/tmp/findmy-cli}/benchmark"
```
`scripts/ring-benchmark2.sh`, remplacer :
```bash
RESULTS_DIR="/tmp/findmy-cli/benchmark2"
```
par :
```bash
RESULTS_DIR="${FINDMY_TMP:-/tmp/findmy-cli}/benchmark2"
```
Puis dans ces deux scripts, remplacer les chemins de scratch restants `/tmp/findmy-cli/bench` par `${FINDMY_TMP:-/tmp/findmy-cli}/bench` (occurrences `screencapture ... -t png` et lectures `open(...)`), via :
```bash
sed -i '' 's#/tmp/findmy-cli/bench#${FINDMY_TMP:-/tmp/findmy-cli}/bench#g' scripts/ring-benchmark.sh scripts/ring-benchmark2.sh
```
*(Ne PAS exécuter ces scripts — ils déclenchent la sonnerie. Modification statique uniquement.)*

- [ ] **Step 2: Mettre à jour CLAUDE.md**

Dans `CLAUDE.md`, remplacer les occurrences de chemin de test :
```
open /tmp/findmy-cli/people.png                              # Inspect screenshot
```
par :
```
open "$FINDMY_TMP/people.png"                                 # Inspect screenshot (default $TMPDIR/findmy)
```
Et remplacer la mention `--keep` :
```
`--keep` preserves the screenshot in `/tmp/findmy-cli/` for debugging OCR issues.
```
par :
```
`--keep` preserves the screenshot in the scratch dir (`$FINDMY_TMP`, default `$TMPDIR/findmy`) for debugging OCR issues.
```

- [ ] **Step 3: Vérifier qu'aucun hardcode `/tmp/findmy-cli` ne reste dans le code/scripts suivis**

Run: `grep -rn "/tmp/findmy-cli" --include='*.go' --include='*.sh' --include='*.swift' . | grep -v openclaw/`
Expected: aucune sortie (tout est passé en `$FINDMY_TMP` / `TmpDir()`).

- [ ] **Step 4: Commit**

```bash
git add scripts/ring-benchmark.sh scripts/ring-benchmark2.sh CLAUDE.md
git commit -m "chore: parametrize scratch dir via FINDMY_TMP in scripts and docs"
```

---

### Task 7: Validation Phase 1 (build complet signé)

- [ ] **Step 1: Build complet + lint + tests**

Run: `make clean && make && go vet ./... && go test ./...`
Expected: `bin/findmy` + `bin/findmy-helper` produits, signés (`signed ... with findmy-cli-signing` si le cert est présent), vet propre, tests PASS.

- [ ] **Step 2: Vérifier l'identifiant de signature**

Run: `codesign -dvv bin/findmy 2>&1 | grep Identifier`
Expected: `Identifier=com.findmy.findmy`.

- [ ] **Step 3: Pas de commit (artefacts bin/ non suivis)** — Phase 1 terminée.

---

## Phase 2 — Provisioning Infra

### Task 8: Go standalone dans Infra/go

**Files:** aucun (opérationnel). Cible : `/Volumes/Disque2/Infra/go/`.

- [ ] **Step 1: Déterminer la version et l'arch**

Run: `go version`
Expected : note la version (ex. `go1.26.3`) et l'arch `darwin-arm64`.

- [ ] **Step 2: Télécharger et extraire le tarball officiel**

Run (adapter `VER` à la version notée) :
```bash
VER=go1.26.3
mkdir -p /Volumes/Disque2/Infra/go
curl -fsSL "https://go.dev/dl/${VER}.darwin-arm64.tar.gz" -o "/tmp/${VER}.tar.gz"
tar -C "/tmp" -xzf "/tmp/${VER}.tar.gz"          # crée /tmp/go
rm -rf "/Volumes/Disque2/Infra/go/${VER#go}"
mv /tmp/go "/Volumes/Disque2/Infra/go/${VER#go}"
ln -sfn "/Volumes/Disque2/Infra/go/${VER#go}" /Volumes/Disque2/Infra/go/current
rm -f "/tmp/${VER}.tar.gz"
```
Expected : `/Volumes/Disque2/Infra/go/current/bin/go` existe.

- [ ] **Step 3: Vérifier le Go d'Infra**

Run: `/Volumes/Disque2/Infra/go/current/bin/go version`
Expected: la version attendue, GOROOT auto-détecté dans Infra.

- [ ] **Step 4: Vérifier que le Makefile l'utilise**

Run: `make -n 2>/dev/null | grep -m1 'Infra/go/current/bin/go' && echo USES_INFRA_GO`
Expected: `USES_INFRA_GO`.

---

### Task 9: Symlinks BetterDisplay dans Infra

**Files:** aucun (opérationnel). Cible : `/Volumes/Disque2/Infra/BetterDisplay/`.

- [ ] **Step 1: Créer les symlinks de visibilité**

Run:
```bash
mkdir -p /Volumes/Disque2/Infra/BetterDisplay
ln -sfn /Applications/BetterDisplay.app /Volumes/Disque2/Infra/BetterDisplay/app
ln -sfn /opt/homebrew/bin/betterdisplaycli /Volumes/Disque2/Infra/BetterDisplay/betterdisplaycli
```
Expected: aucun message d'erreur.

- [ ] **Step 2: Vérifier les cibles**

Run: `ls -lH /Volumes/Disque2/Infra/BetterDisplay/`
Expected: `app` → BetterDisplay.app, `betterdisplaycli` → l'exécutable, les deux résolus.

---

## Phase 3 — Migration filesystem

### Task 10: Déplacer le repo vers Projets/findmy

**Files:** aucun (déplacement de dossier). Source : `~/.findmy-cli`. Cible : `/Volumes/Disque2/Projets/findmy`.

- [ ] **Step 1: S'assurer que tout est committé sur la branche**

Run: `git -C ~/.findmy-cli status --porcelain`
Expected: aucune sortie (working tree propre). Sinon, committer/stasher avant de continuer.

- [ ] **Step 2: Copier le repo (copie, pas move — on garde l'original tant que non validé)**

Run:
```bash
mkdir -p /Volumes/Disque2/Projets
rsync -a --exclude 'bin/' ~/.findmy-cli/ /Volumes/Disque2/Projets/findmy/
```
Expected: copie sans erreur. *(On exclut `bin/` : on rebuildra en place sur Disque2.)*

- [ ] **Step 3: Vérifier l'intégrité git de la copie**

Run: `git -C /Volumes/Disque2/Projets/findmy status && git -C /Volumes/Disque2/Projets/findmy log --oneline -1`
Expected: branche `migrate/disque2-findmy`, working tree propre, dernier commit visible.

---

### Task 11: Swap du daemon — uninstall ancien, build → Apps, install nouveau

**Files:** aucun (opérationnel). Travaille depuis `/Volumes/Disque2/Projets/findmy`.

- [ ] **Step 1: Désinstaller l'ancien daemon (com.findmy-cli.daemon)**

⚠️ Ne PAS utiliser `findmy daemon uninstall` ici : après le rebuild de Task 7, le binaire porte déjà le nouveau label `com.findmy.daemon` et ne retirerait pas l'ancien. Cibler explicitement l'ancien label launchd + son plist :

Run:
```bash
launchctl bootout gui/$(id -u)/com.findmy-cli.daemon 2>/dev/null
# riding out launchd's transient EIO: re-tenter jusqu'à déchargement réel
for i in $(seq 1 15); do
  launchctl print gui/$(id -u)/com.findmy-cli.daemon >/dev/null 2>&1 || break
  launchctl bootout gui/$(id -u)/com.findmy-cli.daemon 2>/dev/null; sleep 0.2
done
rm -f ~/Library/LaunchAgents/com.findmy-cli.daemon.plist
launchctl print gui/$(id -u)/com.findmy-cli.daemon >/dev/null 2>&1 && echo "STILL LOADED" || echo "old daemon gone"
```
Expected: `old daemon gone`, et l'ancien plist supprimé.

- [ ] **Step 2: Build en place sur Disque2 + install vers Apps**

Run:
```bash
cd /Volumes/Disque2/Projets/findmy
make clean && make && make install
```
Expected: binaires signés, copiés dans `/Volumes/Disque2/Apps/findmy/bin/`.

- [ ] **Step 3: Vérifier l'absence de quarantaine sur les binaires installés**

Run: `xattr /Volumes/Disque2/Apps/findmy/bin/findmy /Volumes/Disque2/Apps/findmy/bin/findmy-helper`
Expected: aucune ligne `com.apple.quarantine`. Si présent : `xattr -dr com.apple.quarantine /Volumes/Disque2/Apps/findmy/bin`.

- [ ] **Step 4: Installer le nouveau daemon (com.findmy.daemon)**

Run: `/Volumes/Disque2/Apps/findmy/bin/findmy daemon install`
Expected: `installed: true`. Le plist `~/Library/LaunchAgents/com.findmy.daemon.plist` pointe vers `/Volumes/Disque2/Apps/findmy/bin/findmy`, `FINDMY_CONFIG`/`FINDMY_TMP` présents dans `EnvironmentVariables`.

- [ ] **Step 5: Vérifier le plist généré**

Run: `plutil -p ~/Library/LaunchAgents/com.findmy.daemon.plist`
Expected: `ProgramArguments[0]` = `/Volumes/Disque2/Apps/findmy/bin/findmy` ; `FINDMY_CONFIG` = `/Volumes/Disque2/Apps/findmy/config` ; `FINDMY_TMP` = `/Volumes/Disque2/tmp/findmy` ; `StandardOutPath` = `.../config/daemon.log`.

---

### Task 12: Exclure Disque2/tmp de Time Machine & Spotlight

**Files:** aucun (opérationnel).

- [ ] **Step 1: Créer le dossier scratch et l'exclure de Time Machine**

Run:
```bash
mkdir -p /Volumes/Disque2/tmp/findmy
sudo tmutil addexclusion /Volumes/Disque2/tmp
```
Expected: pas d'erreur (sudo demandé). Vérifier : `tmutil isexcluded /Volumes/Disque2/tmp` → `[Excluded]`.

- [ ] **Step 2: Exclure de Spotlight**

Run: `touch /Volumes/Disque2/tmp/.metadata_never_index`
Expected: fichier créé ; Spotlight cesse d'indexer `Disque2/tmp`.

---

## Phase 4 — TCC, validation, nettoyage

### Task 13: Re-grant TCC (étape manuelle guidée)

**Files:** aucun. **⚠️ Étape utilisateur — Cédric doit agir dans Réglages Système.**

- [ ] **Step 1: Ouvrir les panneaux TCC**

Run:
```bash
open "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture"
open "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"
```
Expected: les deux panneaux s'ouvrent.

- [ ] **Step 2: Re-grant (manuel)**

Dans **Enregistrement de l'écran** ET **Accessibilité** : ajouter / activer `/Volumes/Disque2/Apps/findmy/bin/findmy` et `/Volumes/Disque2/Apps/findmy/bin/findmy-helper` (bouton `+` puis naviguer, ⇧⌘G pour coller le chemin). Retirer les anciennes entrées pointant vers `~/.findmy-cli/bin`. *(Un seul re-grant suffit grâce à la signature stable.)*

- [ ] **Step 3: Recharger le daemon pour qu'il relise TCC**

Run:
```bash
launchctl kickstart -k gui/$(id -u)/com.findmy.daemon
sleep 3
```
Expected: pas d'erreur (kickstart force le redémarrage du daemon).

- [ ] **Step 4: Vérifier les permissions via le daemon**

Run: `/Volumes/Disque2/Apps/findmy/bin/findmy-helper permissions`
Expected: `screenRecording: true`, `accessibility: true`.

---

### Task 14: Reboot de validation

**Files:** aucun. **⚠️ Reboot — prévenir Cédric avant.**

- [ ] **Step 1: Reboot**

Action utilisateur : redémarrer le Mac mini (validation que Disque2 monte avant le login et que le daemon démarre tout seul).

- [ ] **Step 2: Après login, vérifier que Disque2 est monté**

Run: `df -h /Volumes/Disque2 | tail -1`
Expected: ligne `/dev/diskNsM ... /Volumes/Disque2` présente.

- [ ] **Step 3: Vérifier que le daemon est chargé et répond**

Run:
```bash
launchctl print gui/$(id -u)/com.findmy.daemon >/dev/null 2>&1 && echo LOADED
/Volumes/Disque2/Apps/findmy/bin/findmy people --json --keep
```
Expected: `LOADED`, puis du JSON avec des personnes réelles (servi par le daemon).

- [ ] **Step 4: Vérifier que le scratch atterrit sur Disque2**

Run: `ls -t /Volumes/Disque2/tmp/findmy/*.png | head -1`
Expected: un PNG récent (le screenshot du test `--keep` ci-dessus).

---

### Task 15: Nettoyage des anciens chemins Disque 1

**Files:** aucun. **À faire seulement après que Task 14 est 100% vert.**

- [ ] **Step 1: Sanity — confirmer que la nouvelle install fonctionne**

Run: `/Volumes/Disque2/Apps/findmy/bin/findmy people --json | head -c 200`
Expected: du JSON réel. Ne PAS continuer si échec.

- [ ] **Step 2: Supprimer les anciens artefacts**

Run:
```bash
rm -rf ~/.config/findmy-cli
rm -rf /tmp/findmy-cli
# l'ancien plist a déjà été retiré par `daemon uninstall` (Task 11 Step 1) ;
# vérifier qu'il est bien absent :
ls ~/Library/LaunchAgents/com.findmy-cli.daemon.plist 2>/dev/null && echo "STILL THERE — remove it" || echo "old plist gone"
```
Expected: `old plist gone`.

- [ ] **Step 3: Archiver l'ancien repo (après validation complète)**

Run:
```bash
mv ~/.findmy-cli ~/.findmy-cli.migrated-$(date +%Y%m%d)
```
Expected: l'ancien repo est mis de côté (suppression définitive laissée à l'appréciation de Cédric).

- [ ] **Step 4: Pousser la branche**

Run:
```bash
cd /Volumes/Disque2/Projets/findmy
git push -u fork migrate/disque2-findmy
```
Expected: branche poussée. *(Merge vers main + release : décision séparée de Cédric.)*

---

## Notes d'exécution

- **Sécurité destructive** : Task 10 fait une *copie* (rsync), pas un move ; l'original `~/.findmy-cli` reste intact jusqu'à Task 15 Step 3. Backup implicite respecté.
- **Sonnerie** : ne JAMAIS exécuter `scripts/ring-benchmark*.sh` ni déclencher « Émettre un son » pendant les tests (rings family phones).
- **Coûts** : aucun coût API/cloud dans ce plan (tout local).
- **Étapes manuelles** : Task 13 (TCC) et Task 14 (reboot) requièrent Cédric ; le reste est automatisable.
