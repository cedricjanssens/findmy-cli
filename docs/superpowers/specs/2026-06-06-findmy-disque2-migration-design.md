# Migration `findmy-cli` → `findmy` sur Disque2

**Date** : 2026-06-06
**Statut** : design validé, en attente de relecture spec
**Objectif** : sortir tous les artefacts *du projet* de Disque 1 (volume macOS) vers
Disque2, en respectant l'arborescence Apps / Database / Infra / Projets / tmp, et
renommer le projet `findmy-cli` → `findmy` (il n'est plus seulement un CLI mais
aussi un daemon + serveur MCP).

## Contexte

État actuel (tout sur Disque 1) :

| Élément | Chemin actuel |
|---|---|
| Source + Makefile + scripts | `~/.findmy-cli/` |
| Binaires (`findmy`, `findmy-helper`) | `~/.findmy-cli/bin/` — **le daemon tourne d'ici** |
| Config (`aliases.json`) + socket + pid | `~/.config/findmy-cli/` |
| Plist LaunchAgent | `~/Library/LaunchAgents/com.findmy-cli.daemon.plist` |
| Logs + screenshots OCR | `/tmp/findmy-cli/` |

Aujourd'hui source et runtime sont **le même dossier** sur Disque 1, et le plist y
pointe en dur (`/Users/homardjanssens/.findmy-cli/bin/findmy`).

Disque2 : `/dev/disk7s1`, APFS local, 1.5 Ti, monté `nodev,nosuid,noowners`
(**pas `noexec`** → l'exec passe). Racines déjà créées : `Apps/ Database/ Infra/
Projets/`.

Constat clé : **au runtime, findmy ne dépend d'aucun Infra relocalisable** — uniquement
des frameworks/outils système (Vision, AppKit, AVFoundation, CoreML, `screencapture`,
`osascript`, `launchctl`, `mdls`, `security`) et de `FindMy.app`. Tout cela EST macOS et
reste sur Disque 1, ce qui est normal. Le build dépend de Go (relocalisable) et de
Xcode Command Line Tools / `swiftc` (système, reste).

## Layout cible

```
/Volumes/Disque2/
├── Projets/findmy/                  # repo git (source, Makefile, scripts)
├── Apps/findmy/
│   ├── bin/{findmy, findmy-helper}  # signés, le daemon tourne d'ici
│   └── config/{aliases.json, daemon.sock, daemon.pid, daemon.log}
├── Infra/
│   ├── go/{1.26.3/, current -> 1.26.3}   # Go standalone go.dev (GOROOT)
│   └── BetterDisplay/
│       ├── app             -> /Applications/BetterDisplay.app
│       └── betterdisplaycli -> /opt/homebrew/bin/betterdisplaycli
└── tmp/findmy/                      # scratch (screenshots OCR, benchmarks)
```

**Décisions d'arborescence** :
- **Config dans `Apps/findmy/config`** (et non Database) : choix utilisateur. Database
  resterait pour un état volumineux à sauvegarder, ce que findmy n'a pas.
- **tmp centralisé `Disque2/tmp/findmy/`** (option B) plutôt que par-app. Raison décisive :
  hygiène de sauvegarde/Spotlight. Comme `config/` vit *dans* Apps et que `aliases.json`
  mérite Time Machine, on ne peut pas exclure `Apps/` en bloc. Une racine `tmp/` unique
  donne **un seul point d'exclusion** TM + Spotlight pour findmy et toutes les futures apps.
  Les 4 racines décrivent ce qui *dure* ; `tmp/` est leur contrepartie pour ce qui *ne dure pas*.

## Renommage `findmy-cli` → `findmy`

| Cible | De → Vers | Conséquence |
|---|---|---|
| Dossier/repo | `findmy-cli` → `findmy` | gratuit |
| Identifiant codesign | `com.findmy-cli.X` → `com.findmy.X` | change la DR TCC → re-grant |
| Label launchd + plist | `com.findmy-cli.daemon` → `com.findmy.daemon` | uninstall ancien + install nouveau |
| Module Go | `github.com/oshahine/findmy-cli` → `github.com/cedricjanssens/findmy` | sed sur tous les imports |
| Docs/README | cosmétique | — |

Le re-grant TCC étant **de toute façon nécessaire** pour le déménagement de chemin, faire
le renommage identifiant/label en même temps = **un seul re-grant** couvre tout.

**Décision module Go (validée)** : renommer en `github.com/cedricjanssens/findmy`.
Cela enterre le PR-facile vers upstream `oshahine/findmy-cli`, mais le daemon + le serveur
MCP ont déjà fait diverger le fork au point qu'un PR upstream serait un cherry-pick manuel.
Cohérence totale du nommage privilégiée.

## Changements de chemins dans le code

1. **Config** : `daemonDir()` (`internal/findmy/daemon.go`) et `aliasPath()`
   (`internal/findmy/aliases.go`) passent de `~/.config/findmy-cli` à `Apps/findmy/config`.
   Le chemin doit rester dérivable sans hardcoder le point de montage : override par
   variable d'environnement (`FINDMY_CONFIG`), défaut = `Apps/findmy/config` à côté du binaire.
2. **tmp** : créer un **helper unique** `tmpDir()` (override `FINDMY_TMP`, défaut
   `Disque2/tmp/findmy`) remplaçant les **3 hardcodes** `/tmp/findmy-cli` dans
   `cmd/findmy/main.go`, `internal/findmy/mcp.go`, `internal/findmy/daemon.go`. Les scripts
   de benchmark (`scripts/*.sh`) lisent la même variable.
3. **Makefile** :
   - `install` cible `Apps/findmy/bin/` (au lieu de `/usr/local/bin`).
   - `GOROOT` / `PATH` pointent vers `Infra/go/current/bin`.
   - Identifiant codesign `com.findmy.*` (au lieu de `com.findmy-cli.*`).
4. **Plist** (généré par `helpers/findmy-helper/main.swift`) :
   - Label `com.findmy.daemon`, plist `~/Library/LaunchAgents/com.findmy.daemon.plist`
     (le plist **reste** dans `~/Library/LaunchAgents` — launchd n'y lit les agents user
     que là — mais il *pointe* vers Disque2).
   - `ProgramArguments[0]` → `Apps/findmy/bin/findmy`.
   - `StandardOutPath` / `StandardErrorPath` → `Apps/findmy/config/daemon.log`.

## Toolchain & Infra

- **Go** : installer le tarball officiel go.dev dans `Infra/go/1.26.3/`, symlink
  `Infra/go/current → 1.26.3`. `GOROOT=Infra/go/current`. Sa propre upgrade path (manuelle),
  conforme à la définition d'Infra. Le Go Homebrew (`/opt/homebrew/Cellar/go`) devient
  désinstallable (`brew uninstall go`), au choix.
- **BetterDisplay** : composant Infra **runtime tiers** (met la fenêtre FindMy sur un écran
  virtuel pour que `screencapture` n'occupe pas l'écran principal ; upgrade path = cask
  Homebrew). L'app **reste dans `/Applications`** (TCC + login item). On la référence par
  symlinks de visibilité dans `Infra/BetterDisplay/`. **Dépendance environnementale** : non
  invoquée par le code findmy aujourd'hui (configuration manuelle de l'écran virtuel) → à
  documenter dans le README.
- **Mount flags Disque2** (`noowners,nodev,nosuid`) : **on n'y touche pas**. `noexec` est
  absent → exec OK. `noowners` n'affecte ni la vérif de signature ni TCC (TCC juge la
  signature, pas l'ownership) et est sans effet sur un Mac mini mono-utilisateur.
  `nodev`/`nosuid` sont le durcissement par défaut d'APFS sur volume non-boot. Les modifier
  imposerait une entrée `/etc/fstab` par UUID pour zéro bénéfice.

## Pièges (TCC & montage)

1. **Timing de montage (piège #1)** : le LaunchAgent a `RunAtLoad` au login. Si Disque2
   n'est pas monté quand l'agent démarre, le binaire est introuvable et le lancement échoue
   (`KeepAlive:SuccessfulExit=false` ne relance pas un échec de *lancement*). Disque2 est
   APFS local → devrait monter avant le login graphique, **à vérifier par un vrai reboot**,
   pas à supposer.
2. **TCC re-grant unique** : les grants Screen Recording + Accessibility référencent
   l'ancien chemin **et** l'ancien identifiant. La signature stable (`findmy-signing`,
   DR = identifier + cert leaf, cdhash-independent) survit aux rebuilds, mais le changement
   de chemin + d'identifiant impose **un re-grant unique** des 2 binaires à leur nouvelle
   place. Ensuite c'est stable.
3. **Gatekeeper / App Translocation** : binaires buildés *en place* sur Disque2 → pas de
   xattr `com.apple.quarantine` → pas de translocation. **Ne jamais** copier les binaires
   via un transport qui met en quarantaine (download, AirDrop). Au besoin
   `xattr -dr com.apple.quarantine`.
4. **Keychain de signature** : l'identité `findmy-signing` reste dans le login keychain
   (`~/Library/Keychains/`, Disque 1). C'est une identité, pas une empreinte à déplacer.

## Séquence de migration (idempotente)

1. `git clone` / move repo → `Projets/findmy/`.
2. Installer Go standalone dans `Infra/go/` ; créer les symlinks `Infra/BetterDisplay/`.
3. `findmy daemon uninstall` (ancien `com.findmy-cli.daemon`).
4. Build **en place** sur Disque2 (signé `findmy-signing`, pas de quarantaine) →
   `Apps/findmy/bin/`.
5. `findmy daemon install` (nouveau plist `com.findmy.daemon` → chemins Apps/).
6. **Re-grant TCC une fois** : Screen Recording + Accessibility sur les 2 nouveaux binaires.
7. Exclure `Disque2/tmp` de Time Machine (`tmutil addexclusion`) + Spotlight
   (`mdutil -i off` ou `.metadata_never_index`).

## Validation

Reboot, puis vérifier :
- Disque2 monté **avant** le login.
- Daemon `com.findmy.daemon` chargé (`launchctl print gui/<uid>/com.findmy.daemon` exit 0).
- `findmy people` via daemon renvoie des données réelles.
- Screenshots écrits dans `Disque2/tmp/findmy/`.
- Anciens chemins propres : `~/.config/findmy-cli` et `/tmp/findmy-cli` supprimés ;
  ancien plist `com.findmy-cli.daemon.plist` absent.

## Hors périmètre (YAGNI)

- Pas de relocalisation de Homebrew (verrouillé `/opt/homebrew` sur Apple Silicon).
- Pas de modification des frameworks/outils système (= macOS, reste Disque 1).
- Pas de composant Database pour findmy (aucun état volumineux à sauvegarder).
- Pas de modification des flags de montage de Disque2.
