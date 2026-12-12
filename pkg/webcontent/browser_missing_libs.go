//go:build !js

package webcontent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-rod/rod/lib/launcher"
)

// browser_missing_libs.go — turns a browser-launch failure into an actionable
// error. The launcher's error only tells you the browser exited; it does not
// say which libraries are missing or how to fix it. Missing libraries are
// common on minimal Linux hosts, so a failed launch is enriched with the
// missing .so names and a suggested install command.

// sharedLibSegmentRe finds the "error while loading shared libraries:"
// segment of the launcher's error text, which is the only place where the
// missing-library names are actually reported.
var sharedLibSegmentRe = regexp.MustCompile(`(?i)error while loading shared libraries:\s*(.+?)$`)

var soLibraryRe = regexp.MustCompile(`\b(lib[a-zA-Z0-9+._-]+\.so(?:\.[0-9a-zA-Z._-]+)*)`)

// parseErrorMissingLibs extracts the shared-library names the launcher
// reported on stderr (e.g. "chrome: error while loading shared libraries:
// libnss3.so: cannot open shared object file").
func parseErrorMissingLibs(errText string) []string {
	// Restrict the parse to the shared-library segment so resolved-path
	// mentions elsewhere in the message are not mistaken for missing libs.
	// A message without the marker is not a missing-library error at all.
	m := sharedLibSegmentRe.FindStringSubmatch(errText)
	if len(m) != 2 {
		return nil
	}
	segment := m[1]
	seen := map[string]bool{}
	var libs []string
	for _, sub := range soLibraryRe.FindAllStringSubmatch(segment, -1) {
		lib := sub[1]
		if lib == "lib" {
			continue
		}
		if !seen[lib] {
			seen[lib] = true
			libs = append(libs, lib)
		}
	}
	return libs
}

var notFoundSuffixRe = regexp.MustCompile(`^(.*?)\s*=>\s*not\s*found\s*$`)

// parseLddMissing parses `ldd` output for "=> not found" lines and returns
// the missing library names. Lines that resolve fine are ignored.
func parseLddMissing(output string) []string {
	seen := map[string]bool{}
	var libs []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, "=>") {
			continue
		}
		match := notFoundSuffixRe.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		lib := strings.TrimSpace(match[1])
		// ldd prints the resolved path of a library, e.g. a nested dep that
		// itself failed: "/usr/lib/x86_64-linux-gnu/libnss3.so.1 => not found".
		if idx := strings.LastIndex(lib, "/"); idx >= 0 {
			lib = lib[idx+1:]
		}
		if lib == "" || seen[lib] {
			continue
		}
		seen[lib] = true
		libs = append(libs, lib)
	}
	return libs
}

// binaryFromErrorText recovers the binary rod tried to run from the launch
// error itself. Rod embeds the real path (e.g.
// "/tmp/rod/chromium-818858/chrome: error while loading shared libraries:"),
// which is exactly what must be ldd'd — the scan fallback may pick a different
// revision.
func binaryFromErrorText(errText string) string {
	const marker = ": error while loading shared libraries"
	i := strings.LastIndex(errText, marker)
	if i < 0 {
		return ""
	}
	head := errText[:i]
	head = strings.TrimSuffix(head, ":")
	j := strings.LastIndex(head, " ")
	candidate := head
	if j >= 0 {
		candidate = head[j+1:]
	}
	if !strings.Contains(candidate, "/") {
		return ""
	}
	if _, err := os.Stat(candidate); err != nil {
		return ""
	}
	return candidate
}

// newestDownloadedBrowser returns the rod-downloaded Chromium that was most
// recently downloaded (newest chromium-<rev> subdirectory of the rod root
// dir). Returns "" when nothing is cached — a launch that fails before the
// download completed has no browser to ldd.
func newestDownloadedBrowser() string {
	base := launcher.DefaultBrowserDir
	entries, err := os.ReadDir(base)
	if err != nil {
		return ""
	}
	var newest string
	newestNum := -1
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		numStr := strings.TrimPrefix(e.Name(), "chromium-")
		if numStr == e.Name() {
			continue
		}
		num, err := strconv.Atoi(numStr)
		if err != nil {
			continue
		}
		bin := filepath.Join(base, e.Name(), "chrome")
		if _, err := os.Stat(bin); err != nil {
			continue
		}
		if num > newestNum {
			newestNum = num
			newest = bin
		}
	}
	return newest
}

// lddBinary resolves the browser binary that was attempted so ldd can report
// every missing library — not just the first one in the error text. The
// error text names the exact binary rod tried; otherwise the system-browser
// path and the newest downloaded revision are fallbacks. ldd only runs on
// Linux (the only place this failure is actionable today); on other hosts
// the scan below is harmless and the error-text fallback carries the names.
func lddBinary(resolvedSystemBin, errText string) string {
	if bin := binaryFromErrorText(errText); bin != "" {
		return bin
	}
	if resolvedSystemBin != "" {
		return resolvedSystemBin
	}
	if runtime.GOOS != "linux" {
		return ""
	}
	return newestDownloadedBrowser()
}

// missingLibsViaLdd runs ldd on bin and returns every library ldd reports as
// missing. Returns nil when ldd cannot run (non-Linux host, missing tool,
// or timeout) — the caller can still fall back to the names gleaned from the
// error text. The binary here is a browser sprout itself chooses (system or
// its own download), which is the trusted-input assumption documented on the
// caller.
func missingLibsViaLdd(bin string) []string {
	if runtime.GOOS != "linux" {
		return nil
	}
	if _, err := os.Stat(bin); err != nil {
		return nil
	}
	if _, err := exec.LookPath("ldd"); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ldd", bin).CombinedOutput() // #nosec G204 -- "ldd" is LookPath-verified; bin is the sprout binary path
	if err != nil && len(out) == 0 {
		return nil
	}
	return parseLddMissing(string(out))
}

// knownPackages maps a missing .so name to the plain apt package that
// provides it. Only common Chromium dependency names are listed; anything
// else falls back to the library stem so the message is still actionable.
var knownPackages = map[string]string{
	"libnss3.so":             "libnss3",
	"libnspr4.so":            "libnspr4",
	"libasound2.so.2":        "libasound2",
	"libasound.so.2":         "libasound2",
	"libgtk-3.so.0":          "libgtk-3-0",
	"libatk-1.0.so.0":        "libatk1.0-0",
	"libatk-bridge-2.0.so.0": "libatk-bridge2.0-0",
	"libcups.so.2":           "libcups2",
	"libdrm.so.2":            "libdrm2",
	"libgbm.so.1":            "libgbm1",
	"libxkbcommon.so.0":      "libxkbcommon0",
	"libpango-1.0.so.0":      "libpango-1.0-0",
	"libcairo.so.2":          "libcairo2",
	"libx11.so.6":            "libx11-6",
	"libx11-xcb.so.1":        "libx11-xcb1",
	"libxcb.so.1":            "libxcb1",
	"libxcomposite.so.1":     "libxcomposite1",
	"libxdamage.so.1":        "libxdamage1",
	"libxfixes.so.3":         "libxfixes3",
	"libxrandr.so.2":         "libxrandr2",
	"libxext.so.6":           "libxext6",
	"libxi.so.6":             "libxi6",
	"libxtst.so.6":           "libxtst6",
	"libxss.so.1":            "libxss1",
	"libatspi.so.0":          "libatspi2.0-0",
	"libwayland-client.so.0": "libwayland-client0",
	"libexpat.so.1":          "libexpat1",
	"libglib-2.0.so.0":       "libglib2.0-0",
	"libdbus-1.so.3":         "libdbus-1-3",
	"libuuid.so.1":           "libuuid1",
	"libudev.so.1":           "libudev1",
}

// packageForLib returns the apt package that should provide lib, falling
// back to the library stem for unlisted names.
func packageForLib(lib string) string {
	if pkg, ok := knownPackages[lib]; ok {
		return pkg
	}
	stem := strings.Split(lib, ".so")[0]
	if stem == "" {
		return lib
	}
	return stem
}

// t64Renamed lists the packages the Ubuntu 24.04+ time_t transition renamed;
// the t64 suffix is only a candidate for these, never a blind guess.
var t64Renamed = map[string]bool{
	"libasound2":         true,
	"libatk1.0-0":        true,
	"libatk-bridge2.0-0": true,
	"libcups2":           true,
	"libgtk-3-0":         true,
	"libpango-1.0-0":     true,
	"libglib2.0-0":       true,
	"libatspi2.0-0":      true,
}

// t64Variant is the Ubuntu 24.04+ (and Debian trixie) name of a package
// whose 64-bit time_t transition renamed it; empty string for others.
func t64Variant(pkg string) string {
	if !t64Renamed[pkg] {
		return ""
	}
	if strings.HasSuffix(pkg, "t64") {
		return pkg
	}
	return pkg + "t64"
}

// aptPackageAvailable reports whether apt can install pkg, via apt-cache.
// Returns false when apt-cache is unavailable, so callers fall back to a
// best-effort name instead of asserting a fix that may not exist.
func aptPackageAvailable(pkg string) bool {
	if _, err := exec.LookPath("apt-cache"); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "apt-cache", "show", pkg).CombinedOutput() // #nosec G204 -- "apt-cache" is LookPath-verified; pkg comes from the static allowlist above
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "Package: "+pkg)
}

// resolvePackage picks the apt package for lib. On Ubuntu 24.04+ the time_t
// transition renamed packages (e.g. libasound2 -> libasound2t64), so the plain
// name is tried first and the t64 variant only if the plain name is not known
// to apt. Returns the chosen package and whether it is verified.
func resolvePackage(lib string) (string, bool) {
	pkg := packageForLib(lib)
	if aptPackageAvailable(pkg) {
		return pkg, true
	}
	if t64 := t64Variant(pkg); t64 != "" && aptPackageAvailable(t64) {
		return t64, true
	}
	return pkg, false
}

// browserLaunchMissingLibsError carries the actionable missing-library
// details; the original launch error stays as the cause so callers can
// still unwrap it.
type browserLaunchMissingLibsError struct {
	Cause      error
	Libs       []string
	Pkgs       []string
	Suggestion string
}

func (e *browserLaunchMissingLibsError) Error() string {
	return fmt.Sprintf("%v\n\nMissing system libraries: %s\nInstall them with: %s\n(Package names follow Debian/Ubuntu; adjust for your distribution.)",
		e.Cause, strings.Join(e.Libs, ", "), e.Suggestion)
}

func (e *browserLaunchMissingLibsError) Unwrap() error {
	return e.Cause
}

// enrichLaunchError adds the missing libraries and a suggested install
// command to a browser-launch error. When nothing actionable is found it
// returns err unchanged.
func enrichLaunchError(err error, resolvedSystemBin string) error {
	if err == nil {
		return nil
	}
	errText := err.Error()

	// ldd is the source of truth for what is missing; the error text is a
	// fallback when ldd cannot run (non-Linux host, or nothing to ldd).
	libs := missingLibsViaLdd(lddBinary(resolvedSystemBin, errText))
	if len(libs) == 0 {
		libs = parseErrorMissingLibs(errText)
	}
	if len(libs) == 0 {
		return err
	}

	// Dedupe and sort for a stable message.
	seen := map[string]bool{}
	uniq := make([]string, 0, len(libs))
	for _, lib := range libs {
		if !seen[lib] {
			seen[lib] = true
			uniq = append(uniq, lib)
		}
	}
	sort.Strings(uniq)

	// Resolve package names once, verifying via apt when available. A
	// library whose package cannot be found keeps its mapped name but is
	// flagged unverified, so the message does not present the install line
	// as a guaranteed fix.
	packageSet := map[string]bool{}
	var pkgs []string
	var unverifiedLibs []string
	for _, lib := range uniq {
		pkg, verified := resolvePackage(lib)
		if !verified {
			unverifiedLibs = append(unverifiedLibs, lib)
		}
		if !packageSet[pkg] {
			packageSet[pkg] = true
			pkgs = append(pkgs, pkg)
		}
	}
	sort.Strings(pkgs)

	var suggestion string
	if _, err := exec.LookPath("apt-get"); err == nil {
		suggestion = "sudo apt-get install -y " + strings.Join(pkgs, " ")
	} else {
		suggestion = "install the missing libraries for your distribution (e.g. apt-get install " + strings.Join(pkgs, " ") + ")"
	}
	if len(unverifiedLibs) > 0 {
		suggestion += " (unverified package names — adjust for your distribution: " + strings.Join(unverifiedLibs, ", ") + ")"
	}

	return &browserLaunchMissingLibsError{
		Cause:      err,
		Libs:       uniq,
		Pkgs:       pkgs,
		Suggestion: suggestion,
	}
}
