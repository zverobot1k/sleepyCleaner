package rules

import (
	"path/filepath"
	"testing"

	"github.com/zverobot1k/sleepyCleaner/core/internal/protocol"
)

func TestFixedRulesAreWellFormed(t *testing.T) {
	seen := make(map[string]struct{})
	for _, rule := range FixedRules() {
		if rule.ID == "" {
			t.Error("a fixed rule has an empty ID")
		}
		if _, duplicate := seen[rule.ID]; duplicate {
			t.Errorf("rule %q is listed twice", rule.ID)
		}
		seen[rule.ID] = struct{}{}
		if len(rule.RelPath) == 0 {
			t.Errorf("rule %q has no path", rule.ID)
		}
		for _, part := range rule.RelPath {
			if part == "" || filepath.IsAbs(part) || part == ".." {
				t.Errorf("rule %q has an unsafe path element %q", rule.ID, part)
			}
		}
		if rule.Name == "" {
			t.Errorf("rule %q has no fallback name", rule.ID)
		}
		switch rule.Risk {
		case protocol.RiskSafe, protocol.RiskReview, protocol.RiskDangerous:
		default:
			t.Errorf("rule %q has unknown risk %q", rule.ID, rule.Risk)
		}
		switch rule.Group {
		case protocol.GroupCaches, protocol.GroupDeveloper, protocol.GroupLogs,
			protocol.GroupBrowsers, protocol.GroupTrash, protocol.GroupLargeFiles:
		default:
			t.Errorf("rule %q has unknown group %q", rule.ID, rule.Group)
		}
	}
}

func TestExpectedRulesAndRisks(t *testing.T) {
	risks := make(map[string]protocol.Risk)
	for _, rule := range FixedRules() {
		risks[rule.ID] = rule.Risk
	}
	wantReview := []string{XcodeArchives, XcodeDeviceSupport, XcodeSimulators, MavenRepo, Trash}
	for _, id := range wantReview {
		if risks[id] != protocol.RiskReview {
			t.Errorf("%s risk = %q, want review", id, risks[id])
		}
	}
	wantSafe := []string{XcodeDerivedData, XcodeSimulatorCaches, NPMCache, PNPMStore, CargoCache, GradleCache, SafariContainerCache}
	for _, id := range wantSafe {
		if risks[id] != protocol.RiskSafe {
			t.Errorf("%s risk = %q, want safe", id, risks[id])
		}
	}
}

func TestBrowsersAreDistinctAndHaveCaches(t *testing.T) {
	seen := make(map[string]struct{})
	for _, browser := range Browsers() {
		if browser.BundleID == "" || len(browser.SupportDir) == 0 {
			t.Errorf("incomplete browser definition: %+v", browser)
		}
		if _, duplicate := seen[browser.BundleID]; duplicate {
			t.Errorf("browser %q is listed twice", browser.BundleID)
		}
		seen[browser.BundleID] = struct{}{}
	}
	if len(BrowserCacheDirs()) == 0 {
		t.Error("no browser cache directories are listed")
	}
}

func TestLargeFileRisk(t *testing.T) {
	tests := map[string]protocol.Risk{
		"installer.dmg":                protocol.RiskReview,
		"BACKUP.ZIP":                   protocol.RiskReview,
		"archive.tar.gz":               protocol.RiskReview,
		"firmware.ipsw":                protocol.RiskReview,
		"package.pkg":                  protocol.RiskReview,
		"home-video.mov":               protocol.RiskDangerous,
		"Photos Library.photoslibrary": protocol.RiskDangerous,
		"Xcode.app":                    protocol.RiskDangerous,
		"notes.txt":                    protocol.RiskDangerous,
		"no-extension":                 protocol.RiskDangerous,
	}
	for name, want := range tests {
		if got := LargeFileRisk(name); got != want {
			t.Errorf("LargeFileRisk(%q) = %q, want %q", name, got, want)
		}
	}
}
