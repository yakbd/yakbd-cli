// Command release builds every asset of a release into one folder (docs/release.md). Run from the repository root:
//
//	go run ./tools/release -version 0.4.0 -o DIR
//	go run ./tools/release -version 0.4.0 -check   # only the version rules below
//	go run ./tools/release -manifest DIR -product yakbd-gui -version 0.4.0   # only DIR/release.json, for the editor's release
//
// It writes, for version V:
//
//	yakbd-cli-setup.exe               the tool's installer (x86, x64 and arm64 builds of yakbd.exe; docs/installer-cli.md §12)
//	yakbd-linux-amd64.tar.gz      yakbd for Linux on x86-64, LICENSE, NOTICE
//	yakbd-linux-arm64.tar.gz      the same for Linux on ARM64
//	yakbd-macos.tar.gz            yakbd for macOS as one universal binary (x86-64 and arm64; macho.go), LICENSE, NOTICE
//	release.json                  the release manifest of the update check (internal/update, docs/updates.md): version, tag and
//	                              the size and SHA-256 of every file above
//	SHA256SUMS                    one "<sha256>  <name>" line per file above, release.json included, sorted by name
//
// Every build has fixed flags and environment (internal/relbuild) and the archives have fixed times, owners and modes, so
// two runs on the same commit with the same Go give the same bytes, in any folder; the release workflow checks it.
// V has no "v" and one of two forms: major.minor.patch (a release; it must equal the tool's own version, internal/cli
// VersionString), or major.minor.patch-rehearsal.N (a trial run of the release workflow, any numbers). A release never
// has another suffix.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/yakbd/yakbd-cli/internal/cli"
	"github.com/yakbd/yakbd-cli/internal/relbuild"
	"github.com/yakbd/yakbd-cli/internal/semver"
	"github.com/yakbd/yakbd-cli/internal/update"
)

// checkVersion applies the rules of the package comment.
func checkVersion(v string) error {
	if semver.IsRehearsal(v) {
		return nil
	}
	if !semver.IsRelease(v) {
		return fmt.Errorf("version %q is neither major.minor.patch such as 0.4.0 nor a rehearsal such as 0.4.0-rehearsal.1 (no leading v, no other suffix)", v)
	}
	if tool := cli.VersionString(); v != tool {
		return fmt.Errorf("version %s is not the tool's own version %s (internal/cli Version, PreRelease): change one of them", v, tool)
	}
	return nil
}

// archiveTime is the modification time of every archive entry.
var archiveTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// tarGz writes a gzip-compressed tar (USTAR) of the given files (name, bytes) in the given order, with fixed times,
// owner 0 without names and mode 0755 for yakbd, 0644 otherwise; the gzip header has no name and no time.
func tarGz(files [][2]any) ([]byte, error) {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	tw := tar.NewWriter(zw)
	for _, f := range files {
		name, data := f[0].(string), f[1].([]byte)
		mode := int64(0o644)
		if name == "yakbd" {
			mode = 0o755
		}
		h := &tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: mode, Size: int64(len(data)), ModTime: archiveTime, Format: tar.FormatUSTAR}
		if err := tw.WriteHeader(h); err != nil {
			return nil, err
		}
		if _, err := tw.Write(data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// sums is the SHA256SUMS file of the given assets.
func sums(assets map[string][]byte) []byte {
	names := make([]string, 0, len(assets))
	for n := range assets {
		names = append(names, n)
	}
	sort.Strings(names)
	var b bytes.Buffer
	for _, n := range names {
		h := sha256.Sum256(assets[n])
		fmt.Fprintf(&b, "%s  %s\n", hex.EncodeToString(h[:]), n)
	}
	return b.Bytes()
}

// Assets builds every asset of version v from the module at root.
func Assets(root, v string) (map[string][]byte, error) {
	if err := checkVersion(v); err != nil {
		return nil, err
	}
	license, err := os.ReadFile(filepath.Join(root, "LICENSE"))
	if err != nil {
		return nil, err
	}
	notice, err := os.ReadFile(filepath.Join(root, "NOTICE"))
	if err != nil {
		return nil, err
	}
	assets := map[string][]byte{}
	setup, _, err := relbuild.Setup(root, v, v)
	if err != nil {
		return nil, err
	}
	assets["yakbd-cli-setup.exe"] = setup
	bin := map[string][]byte{}
	for _, t := range [][2]string{{"linux", "amd64"}, {"linux", "arm64"}, {"darwin", "amd64"}, {"darwin", "arm64"}} {
		if bin[t[0]+"-"+t[1]], err = relbuild.Build(root, "./cmd/yakbd", t[0], t[1], false, v); err != nil {
			return nil, err
		}
	}
	universal, err := fatMachO(bin["darwin-amd64"], bin["darwin-arm64"])
	if err != nil {
		return nil, err
	}
	for name, exe := range map[string][]byte{"linux-amd64": bin["linux-amd64"], "linux-arm64": bin["linux-arm64"], "macos": universal} {
		a, err := tarGz([][2]any{{"yakbd", exe}, {"LICENSE", license}, {"NOTICE", notice}})
		if err != nil {
			return nil, err
		}
		assets["yakbd-"+name+".tar.gz"] = a // version-free names: docs link releases/latest/download/<name>
	}
	if assets[update.ManifestName], err = update.NewManifest("yakbd", v, assets); err != nil {
		return nil, err
	}
	assets["SHA256SUMS"] = sums(assets)
	return assets, nil
}

func main() {
	version := flag.String("version", "", "release version without v: 0.4.0, or 0.4.0-rehearsal.1 for a trial run")
	out := flag.String("o", "", "output folder (created; must not exist)")
	check := flag.Bool("check", false, "only check the version")
	manifest := flag.String("manifest", "", "only write release.json into this folder of release files (-product, -version)")
	product := flag.String("product", "yakbd", "with -manifest: yakbd or yakbd-gui")
	flag.Parse()
	if *manifest != "" {
		if err := writeManifest(*manifest, *product, *version); err != nil {
			fmt.Fprintln(os.Stderr, "release:", err)
			os.Exit(1)
		}
		return
	}
	if *check {
		if err := checkVersion(*version); err != nil {
			fmt.Fprintln(os.Stderr, "release:", err)
			os.Exit(1)
		}
		return
	}
	if *version == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/release -version V -o DIR")
		os.Exit(2)
	}
	if _, err := os.Stat(*out); err == nil {
		fmt.Fprintf(os.Stderr, "release: %s exists\n", *out)
		os.Exit(1)
	}
	assets, err := Assets(".", *version)
	if err == nil {
		err = os.MkdirAll(*out, 0o755)
	}
	for n, b := range assets {
		if err != nil {
			break
		}
		err = os.WriteFile(filepath.Join(*out, n), b, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
	os.Stdout.Write(assets["SHA256SUMS"])
}

// writeManifest writes dir/release.json for the release files in dir (every regular file but SHA256SUMS and an
// earlier release.json) of product at version v. The editor's release workflow runs it on its own files from a
// checkout of the CLI's release tag; it writes SHA256SUMS afterwards, so that SHA256SUMS lists release.json.
func writeManifest(dir, product, v string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	files := map[string][]byte{}
	for _, e := range entries {
		if !e.Type().IsRegular() || e.Name() == "SHA256SUMS" || e.Name() == update.ManifestName {
			continue
		}
		if files[e.Name()], err = os.ReadFile(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	b, err := update.NewManifest(product, v, files)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, update.ManifestName), b, 0o644)
}
