// Package rules describes what SleepyCleaner looks for: fixed cache and
// developer locations, per-app and per-browser expansions, and the large-file
// heuristic. The package holds data only; internal/scanner turns it into
// filesystem measurements.
//
// The helper never sends human-readable text: every finding carries a rule
// identifier that the app localizes.
package rules

import (
	"path/filepath"
	"strings"

	"github.com/zverobot1k/sleepyCleaner/core/internal/protocol"
)

// NoteAppRunning refines a finding: the app that owns this cache is running,
// so removing the cache may disrupt it right now.
const NoteAppRunning = "app_running"

// Rule identifiers. Each one maps to a localized title, explanation and icon
// in the app.
const (
	AppCaches            = "app-caches"
	XcodeDerivedData     = "xcode-derived-data"
	XcodeArchives        = "xcode-archives"
	XcodeDeviceSupport   = "xcode-device-support"
	XcodeSimulatorCaches = "xcode-simulator-caches"
	XcodeSimulators      = "xcode-simulators"
	NPMCache             = "npm-cache"
	PNPMStore            = "pnpm-store"
	CargoCache           = "cargo-cache"
	GradleCache          = "gradle-cache"
	MavenRepo            = "maven-repo"
	UserLogs             = "user-logs"
	BrowserCache         = "browser-cache"
	SafariContainerCache = "safari-container-cache"
	Trash                = "trash"
	LargeFile            = "large-file"
)

// Fixed is a rule that measures a single location under the home directory.
type Fixed struct {
	ID       string
	Group    protocol.Group
	Risk     protocol.Risk
	Name     string
	BundleID string
	// RelPath is the location relative to the home directory.
	RelPath []string
}

// FixedRules returns the single-location rules in display order.
func FixedRules() []Fixed {
	return []Fixed{
		{
			ID:      XcodeDerivedData,
			Group:   protocol.GroupDeveloper,
			Risk:    protocol.RiskSafe,
			Name:    "DerivedData",
			RelPath: []string{"Library", "Developer", "Xcode", "DerivedData"},
		},
		{
			ID:      XcodeArchives,
			Group:   protocol.GroupDeveloper,
			Risk:    protocol.RiskReview,
			Name:    "Xcode Archives",
			RelPath: []string{"Library", "Developer", "Xcode", "Archives"},
		},
		{
			ID:      XcodeDeviceSupport,
			Group:   protocol.GroupDeveloper,
			Risk:    protocol.RiskReview,
			Name:    "iOS DeviceSupport",
			RelPath: []string{"Library", "Developer", "Xcode", "iOS DeviceSupport"},
		},
		{
			ID:      XcodeSimulatorCaches,
			Group:   protocol.GroupDeveloper,
			Risk:    protocol.RiskSafe,
			Name:    "CoreSimulator Caches",
			RelPath: []string{"Library", "Developer", "CoreSimulator", "Caches"},
		},
		{
			ID:      XcodeSimulators,
			Group:   protocol.GroupDeveloper,
			Risk:    protocol.RiskReview,
			Name:    "Simulators",
			RelPath: []string{"Library", "Developer", "CoreSimulator", "Devices"},
		},
		{
			ID:      NPMCache,
			Group:   protocol.GroupDeveloper,
			Risk:    protocol.RiskSafe,
			Name:    "npm cache",
			RelPath: []string{".npm", "_cacache"},
		},
		{
			ID:      PNPMStore,
			Group:   protocol.GroupDeveloper,
			Risk:    protocol.RiskSafe,
			Name:    "pnpm store",
			RelPath: []string{"Library", "pnpm", "store"},
		},
		{
			ID:      CargoCache,
			Group:   protocol.GroupDeveloper,
			Risk:    protocol.RiskSafe,
			Name:    "Cargo cache",
			RelPath: []string{".cargo", "registry", "cache"},
		},
		{
			ID:      GradleCache,
			Group:   protocol.GroupDeveloper,
			Risk:    protocol.RiskSafe,
			Name:    "Gradle cache",
			RelPath: []string{".gradle", "caches"},
		},
		{
			ID:      MavenRepo,
			Group:   protocol.GroupDeveloper,
			Risk:    protocol.RiskReview,
			Name:    "Maven repository",
			RelPath: []string{".m2", "repository"},
		},
		{
			ID:       SafariContainerCache,
			Group:    protocol.GroupBrowsers,
			Risk:     protocol.RiskSafe,
			Name:     "Safari",
			BundleID: "com.apple.Safari",
			RelPath:  []string{"Library", "Containers", "com.apple.Safari", "Data", "Library", "Caches"},
		},
		{
			ID:    Trash,
			Group: protocol.GroupTrash,
			Risk:  protocol.RiskReview,
			Name:  "Trash",
			// The home-relative trash folder; /Volumes/*/.Trashes belongs to
			// other volumes and is out of scope.
			RelPath: []string{".Trash"},
		},
	}
}

// Browser is a Chromium-style browser whose profile caches can be removed
// without losing bookmarks, history or passwords.
type Browser struct {
	BundleID string
	// SupportDir is the folder under ~/Library/Application Support that holds
	// the browser's profiles.
	SupportDir []string
}

// Browsers returns the supported browsers. Missing folders are simply
// skipped by the scanner, so the list can include browsers that are not
// installed.
func Browsers() []Browser {
	return []Browser{
		{BundleID: "com.google.Chrome", SupportDir: []string{"Google", "Chrome"}},
		{BundleID: "company.thebrowser.Browser", SupportDir: []string{"Arc", "User Data"}},
		{BundleID: "com.brave.Browser", SupportDir: []string{"BraveSoftware", "Brave-Browser"}},
		{BundleID: "com.microsoft.edgemac", SupportDir: []string{"Microsoft Edge"}},
		{BundleID: "org.chromium.Chromium", SupportDir: []string{"Chromium"}},
		{BundleID: "com.vivaldi.Vivaldi", SupportDir: []string{"Vivaldi"}},
	}
}

// BrowserCacheDirs are the regenerable cache folders inside a browser
// profile. Everything else in the profile (cookies, history, logins) is
// personal data and is never offered as browser cache.
func BrowserCacheDirs() [][]string {
	return [][]string{
		{"Cache"},
		{"Code Cache"},
		{"GPUCache"},
		{"Service Worker", "CacheStorage"},
		{"Service Worker", "ScriptCache"},
	}
}

// LargeFileDirs are the user folders searched for files at or above the large
// file threshold, relative to the home directory.
func LargeFileDirs() [][]string {
	return [][]string{
		{"Downloads"},
		{"Desktop"},
		{"Documents"},
		{"Movies"},
		{"Pictures"},
	}
}

// archiveExtensions lists file types that are re-downloadable installers or
// archives. Large files with these extensions are flagged as "review" instead
// of "dangerous personal data".
var archiveExtensions = map[string]struct{}{
	".7z":          {},
	".bz2":         {},
	".dmg":         {},
	".gz":          {},
	".img":         {},
	".ipsw":        {},
	".iso":         {},
	".mpkg":        {},
	".pkg":         {},
	".rar":         {},
	".sparseimage": {},
	".tar":         {},
	".tbz":         {},
	".tbz2":        {},
	".tgz":         {},
	".txz":         {},
	".xip":         {},
	".xz":          {},
	".zip":         {},
	".zst":         {},
}

// LargeFileRisk classifies a large file by its name: installers and archives
// are re-downloadable, everything else may be irreplaceable personal data.
func LargeFileRisk(name string) protocol.Risk {
	ext := strings.ToLower(filepath.Ext(name))
	if _, ok := archiveExtensions[ext]; ok {
		return protocol.RiskReview
	}
	return protocol.RiskDangerous
}
