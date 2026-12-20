package keyd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/target/keyd/build"
)

const example = "../../testdata/kbl-spec/examples/keyd-latin-deadkey.kbl.json"

func built(t *testing.T, path string) (*build.Result, string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l, r := kbljson.Read(b, path)
	if l == nil {
		t.Fatal(r.Summary())
	}
	res, br := build.Build(l, build.Options{})
	if res == nil {
		t.Fatal(br.Summary())
	}
	return res, l.Metadata.Name
}

func extract(t *testing.T, data []byte, dir string) []string {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var names []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return names
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name)
		p := filepath.Join(dir, filepath.FromSlash(h.Name))
		if h.Typeflag == tar.TypeDir {
			os.MkdirAll(p, 0o755)
			continue
		}
		b, _ := io.ReadAll(tr)
		os.WriteFile(p, b, os.FileMode(h.Mode))
	}
}

// TestInstallScript runs install.sh with a fake keyd and sudo on PATH (no root), in a temporary home, with
// KEYD_CONFIG_DIR and KEYD_COMPOSE in the temporary folder: sudo runs exactly the copy and keyd reload (removal and
// keyd reload on uninstall); the compose block goes to a new ~/.XCompose, or next to the user's own Compose file,
// which uninstall leaves as it was; a compose line keyd's file lacks gives a warning.
func TestInstallScript(t *testing.T) {
	for _, tool := range []string{"sh", "awk", "grep"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("no " + tool)
		}
	}
	res, title := built(t, example)
	data, err := Archive(res, title)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	names := extract(t, data, dir)
	if got := strings.Join(names, " "); got != "fo_t_k0_keyd/ fo_t_k0_keyd/fo_t_k0_keyd.conf fo_t_k0_keyd/fo_t_k0_keyd.compose fo_t_k0_keyd/install.sh fo_t_k0_keyd/README" {
		t.Errorf("archive: %s", got)
	}
	script := filepath.Join(dir, "fo_t_k0_keyd", "install.sh")
	bin := filepath.Join(dir, "bin")
	os.MkdirAll(bin, 0o755)
	log := filepath.Join(dir, "calls.log")
	os.WriteFile(filepath.Join(bin, "sudo"), []byte("#!/bin/sh\necho \"sudo $*\" >> \""+log+"\"\nexec \"$@\"\n"), 0o755)
	os.WriteFile(filepath.Join(bin, "keyd"), []byte("#!/bin/sh\necho \"keyd $*\" >> \""+log+"\"\n"), 0o755)
	etc := filepath.Join(dir, "etc-keyd")
	os.MkdirAll(etc, 0o755)
	full := filepath.Join(dir, "keyd.compose")
	os.WriteFile(full, res.Compose, 0o644)
	run := func(home string, env []string, args ...string) (string, error) {
		cmd := exec.Command("sh", append([]string{script}, args...)...)
		cmd.Env = append([]string{"HOME=" + home, "PATH=" + bin + ":" + os.Getenv("PATH"), "KEYD_CONFIG_DIR=" + etc, "KEYD_COMPOSE=" + full}, env...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	must := func(home string, env []string, args ...string) string {
		t.Helper()
		out, err := run(home, env, args...)
		if err != nil {
			t.Fatalf("install.sh %v: %v\n%s", args, err, out)
		}
		return out
	}
	calls := func() string {
		b, _ := os.ReadFile(log)
		os.Remove(log)
		return strings.ReplaceAll(string(b), dir, "D")
	}

	home := filepath.Join(dir, "h1")
	os.MkdirAll(home, 0o755)
	out := must(home, nil)
	if !strings.HasPrefix(out, "Installing the keyd layout fo_t_k0_keyd:\n  sudo cp fo_t_k0_keyd.conf ") || strings.Contains(out, "warning") {
		t.Errorf("output:\n%s", out)
	}
	if got := calls(); got != "sudo cp D/fo_t_k0_keyd/fo_t_k0_keyd.conf D/etc-keyd/fo_t_k0_keyd.conf\nsudo keyd reload\nkeyd reload\n" {
		t.Errorf("calls:\n%s", got)
	}
	if c, _ := os.ReadFile(filepath.Join(etc, "fo_t_k0_keyd.conf")); string(c) != string(res.Conf) {
		t.Error("the .conf was not copied")
	}
	must(home, nil) // again: the block is replaced, not added
	calls()
	x, _ := os.ReadFile(filepath.Join(home, ".XCompose"))
	if !strings.HasPrefix(string(x), "# Created by yakbd\ninclude \"%L\"\n# yakbd keyd fo_t_k0_keyd begin\n<Cancel> <0> <1> <7> : \"«\"\n") ||
		strings.Count(string(x), "# yakbd keyd fo_t_k0_keyd begin") != 1 {
		t.Errorf(".XCompose:\n%s", x)
	}
	must(home, nil, "--uninstall")
	if got := calls(); got != "sudo rm -f D/etc-keyd/fo_t_k0_keyd.conf\nsudo keyd reload\nkeyd reload\n" {
		t.Errorf("uninstall calls:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".XCompose")); err == nil {
		t.Error("~/.XCompose left after uninstall")
	}
	if _, err := os.Stat(filepath.Join(etc, "fo_t_k0_keyd.conf")); err == nil {
		t.Error(".conf left after uninstall")
	}

	// the user's own Compose file: a backup, a block, and after uninstall the file as it was
	home = filepath.Join(dir, "h2")
	os.MkdirAll(filepath.Join(home, ".config"), 0o755)
	comp := "include \"%L\"\n<Multi_key> <x> <x> : \"×\"\n"
	os.WriteFile(filepath.Join(home, ".config", "XCompose"), []byte(comp), 0o644)
	// keyd's compose file lacks one line: a warning, and the install goes on
	os.WriteFile(full, res.Compose[strings.IndexByte(string(res.Compose), '\n')+1:], 0o644)
	out = must(home, nil)
	if !strings.Contains(out, "install.sh: warning: 1 of the layout's compose lines are not in") {
		t.Errorf("no warning for a differing keyd compose file:\n%s", out)
	}
	calls()
	c, _ := os.ReadFile(filepath.Join(home, ".config", "XCompose"))
	if !strings.HasPrefix(string(c), comp+"# yakbd keyd fo_t_k0_keyd begin\n") {
		t.Errorf("~/.config/XCompose:\n%s", c)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".config", "XCompose.yakbd-backup")); string(b) != comp {
		t.Error("no backup")
	}
	must(home, nil, "--uninstall")
	calls()
	if c, _ := os.ReadFile(filepath.Join(home, ".config", "XCompose")); string(c) != comp {
		t.Errorf("after uninstall:\n%s", c)
	}

	// a .conf of the same name that yakbd did not write for this layout (the user's own): install stops and changes
	// nothing, uninstall leaves it alone
	own := "[ids]\n*\n\n[main]\ncapslock = esc\n"
	conf := filepath.Join(etc, "fo_t_k0_keyd.conf")
	os.WriteFile(conf, []byte(own), 0o644)
	home = filepath.Join(dir, "h4")
	os.MkdirAll(home, 0o755)
	out, err = run(home, nil)
	if err == nil || !strings.Contains(out, "exists and was not written by yakbd for this layout") || !strings.Contains(out, "targets.keyd.name") || calls() != "" {
		t.Errorf("install over the user's own .conf: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(home, ".XCompose")); err == nil {
		t.Error("install over the user's own .conf: ~/.XCompose written")
	}
	out = must(home, nil, "--uninstall")
	if c, _ := os.ReadFile(conf); string(c) != own || !strings.Contains(out, "left alone") || calls() != "" {
		t.Errorf("uninstall with the user's own .conf:\n%s", out)
	}
	os.Remove(conf)

	// installed, then keyd removed: uninstall still removes the .conf and the compose block, without keyd reload
	home = filepath.Join(dir, "h5")
	os.MkdirAll(home, 0o755)
	must(home, nil)
	calls()

	// no keyd: nothing is changed
	nokeyd := filepath.Join(dir, "nokeyd")
	os.MkdirAll(nokeyd, 0o755)
	os.Rename(filepath.Join(bin, "keyd"), filepath.Join(nokeyd, "keyd"))
	out = must(home, nil, "--uninstall")
	if got := calls(); got != "sudo rm -f D/etc-keyd/fo_t_k0_keyd.conf\n" || !strings.Contains(out, "no keyd reload") {
		t.Errorf("uninstall without keyd: calls %q\n%s", got, out)
	}
	if _, err := os.Stat(filepath.Join(home, ".XCompose")); err == nil {
		t.Error("uninstall without keyd: ~/.XCompose left")
	}
	if _, err := os.Stat(conf); err == nil {
		t.Error("uninstall without keyd: .conf left")
	}

	home = filepath.Join(dir, "h3")
	os.MkdirAll(home, 0o755)
	out, err = run(home, nil)
	if err == nil || !strings.Contains(out, "keyd is not installed") || calls() != "" {
		t.Errorf("without keyd: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(home, ".XCompose")); err == nil {
		t.Error("without keyd: ~/.XCompose written")
	}
}

// TestNoCompose: a layout of ASCII characters only has no compose file, and its install.sh touches no Compose file.
func TestNoCompose(t *testing.T) {
	res, title := built(t, "../../testdata/keyd/keyd-ascii-dvorak.kbl.json")
	if len(res.Compose) != 0 {
		t.Fatalf("compose lines: %s", res.Compose)
	}
	data, _ := Archive(res, title)
	dir := t.TempDir()
	if got := strings.Join(extract(t, data, dir), " "); strings.Contains(got, ".compose") {
		t.Errorf("archive: %s", got)
	}
	if s := string(InstallScript(res)); !strings.Contains(s, "COMPOSE=''") {
		t.Error("install.sh with compose lines")
	}
}
