package commands

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DeprecatedLuar/luxos/internal/config"
	"github.com/DeprecatedLuar/luxos/internal/modules"
	"github.com/DeprecatedLuar/luxos/internal/password"
	"github.com/DeprecatedLuar/luxos/internal/paths"
	"github.com/DeprecatedLuar/luxos/internal/templates"
	"github.com/DeprecatedLuar/luxos/internal/ui"
)

func TestSyncUsers_OnlyBuiltUsers(t *testing.T) {
	h := userHost(t, "users/ana")
	if err := syncUsers(ui.NewProgress(io.Discard), mustBuiltUsers(t, h)); err != nil {
		t.Fatal(err)
	}
	ana, _ := h.Find("ana")
	bob, _ := h.Find("bob")
	x, _ := h.Find("x")
	if _, err := os.Stat(filepath.Join(ana.Abs, "account.nix")); err != nil {
		t.Errorf("selected ana: %v", err)
	}
	if _, err := os.Stat(filepath.Join(bob.Abs, "account.nix")); !os.IsNotExist(err) {
		t.Error("unselected bob got account.nix")
	}
	if _, err := os.Stat(filepath.Join(x.Abs, "account.nix")); !os.IsNotExist(err) {
		t.Error("non-user unit got account.nix")
	}
}

func TestSyncUsers_SeedsUserSelection(t *testing.T) {
	h := userHost(t, "users/ana")
	if err := syncUsers(ui.NewProgress(io.Discard), mustBuiltUsers(t, h)); err != nil {
		t.Fatal(err)
	}
	host, err := os.ReadFile(filepath.Join(h.HostDir, "modules", "default.nix"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(host), "packages.nix") {
		t.Errorf("starter enabled on the host:\n%s", host)
	}
	ana, _ := h.Find("ana")
	user, err := os.ReadFile(config.UserSelectionPath(ana.Abs))
	if err != nil || !strings.Contains(string(user), "./packages.nix") {
		t.Errorf("user selection = %q, %v", user, err)
	}
}

// userHost loads a host with shared users ana and bob and a non-user unit x,
// selecting the shared units named in selected.
func userHost(t *testing.T, selected ...string) *modules.Host {
	t.Helper()
	root := t.TempDir()
	modulesDir := filepath.Join(root, "modules")
	hostDir := filepath.Join(root, "hosts", "box")
	files := []string{
		filepath.Join(modulesDir, "users", "ana", "default.nix"),
		filepath.Join(modulesDir, "users", "bob", "default.nix"),
		filepath.Join(modulesDir, "desktop", "x", "default.nix"),
	}
	lines := ""
	for _, name := range selected {
		lines += "    ../" + name + "\n"
	}
	vendored, err := templates.File("user/default.nix")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		data := []byte("{ }")
		if filepath.Base(filepath.Dir(filepath.Dir(f))) != "desktop" {
			data = vendored
		}
		if err := os.WriteFile(f, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(hostDir, "modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	sel := "{ ... }:\n{\n  imports = [\n" + lines + "  ];\n}\n"
	if err := os.WriteFile(filepath.Join(hostDir, "modules", "default.nix"), []byte(sel), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := modules.Load(modulesDir, hostDir, "")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestCheckPasswords_OnlyBuiltUsers(t *testing.T) {
	h := userHost(t, "users/ana")
	err := checkPasswords(ui.NewProgress(io.Discard), mustBuiltUsers(t, h), t.TempDir(), os.Getuid())
	if err == nil || !strings.Contains(err.Error(), "no user can log in") {
		t.Fatalf("err = %v, want no user can log in", err)
	}
	var buf strings.Builder
	err = checkPasswords(ui.NewProgress(&buf), mustBuiltUsers(t, h), t.TempDir(), os.Getuid())
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(buf.String(), "luxos user passwd ana") {
		t.Errorf("output %q does not name luxos user passwd ana", buf.String())
	}
	if strings.Contains(buf.String(), "bob") {
		t.Errorf("unselected bob was checked: %s", buf.String())
	}
}

// pullAna makes the shared unit x pull users/ana through luxos.modules.
func pullAna(t *testing.T, h *modules.Host) {
	t.Helper()
	x, _ := h.Find("x")
	pull := "{ luxos, ... }:\n{\n  imports = luxos.modules [ \"ana\" ];\n}\n"
	if err := os.WriteFile(filepath.Join(x.Abs, "default.nix"), []byte(pull), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckPasswords_PulledUser(t *testing.T) {
	skipIfNoNix(t)
	h := userHost(t, "desktop/x")
	pullAna(t, h)
	var buf strings.Builder
	err := checkPasswords(ui.NewProgress(&buf), mustBuiltUsers(t, h), t.TempDir(), os.Getuid())
	if err == nil || !strings.Contains(err.Error(), "no user can log in") {
		t.Fatalf("err = %v, want no user can log in", err)
	}
	if !strings.Contains(buf.String(), "luxos user passwd ana") {
		t.Errorf("pulled ana not checked: %s", buf.String())
	}
	if strings.Contains(buf.String(), "bob") {
		t.Errorf("unbuilt bob was checked: %s", buf.String())
	}
}

func TestBuiltUsers(t *testing.T) {
	skipIfNoNix(t)
	h := userHost(t, "desktop/x")
	pullAna(t, h)
	users, err := builtUsers(h)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range users {
		got = append(got, m.Name+"="+m.Path)
	}
	want := "ana=users/ana"
	if strings.Join(got, ",") != want {
		t.Errorf("built users = %v, want %s", got, want)
	}
}

func TestCheckPasswords_ReportsEveryFailure(t *testing.T) {
	h := userHost(t, "users/ana", "users/bob")
	var buf strings.Builder
	err := checkPasswords(ui.NewProgress(&buf), mustBuiltUsers(t, h), t.TempDir(), os.Getuid())
	if err == nil || !strings.Contains(err.Error(), "no user can log in") {
		t.Fatalf("err = %v, want no user can log in", err)
	}
	for _, name := range []string{"ana", "bob"} {
		if !strings.Contains(buf.String(), "luxos user passwd "+name) {
			t.Errorf("output does not name %s: %s", name, buf.String())
		}
	}
}

// skipIfNoPasswordTools skips when age, age-keygen or mkpasswd is missing.
func skipIfNoPasswordTools(t *testing.T) {
	t.Helper()
	for _, bin := range []string{"age", "age-keygen", "mkpasswd"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not available", bin)
		}
	}
}

// givePassword writes a password file for the user unit name of h and stores
// its key in keys.
func givePassword(t *testing.T, h *modules.Host, keys, name string) {
	t.Helper()
	secret, err := password.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	pub, err := password.PublicKey(secret)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := password.Hash("pw")
	if err != nil {
		t.Fatal(err)
	}
	enc, err := password.Encrypt(hash, pub)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := h.Find(name)
	if err := os.WriteFile(filepath.Join(m.Abs, password.File), enc, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := password.WriteKey(keys, name, secret); err != nil {
		t.Fatal(err)
	}
}

func TestCheckPasswords_AllPass(t *testing.T) {
	skipIfNoPasswordTools(t)
	h := userHost(t, "users/ana", "users/bob")
	keys := t.TempDir()
	for _, name := range []string{"ana", "bob"} {
		givePassword(t, h, keys, name)
	}
	if err := checkPasswords(ui.NewProgress(io.Discard), mustBuiltUsers(t, h), keys, os.Getuid()); err != nil {
		t.Errorf("all users pass: %v", err)
	}
}

func TestCheckPasswords_OneUserCanLogIn(t *testing.T) {
	skipIfNoPasswordTools(t)
	h := userHost(t, "users/ana", "users/bob")
	keys := t.TempDir()
	givePassword(t, h, keys, "ana")
	var buf strings.Builder
	if err := checkPasswords(ui.NewProgress(&buf), mustBuiltUsers(t, h), keys, os.Getuid()); err != nil {
		t.Fatalf("ana can log in: %v", err)
	}
	if !strings.Contains(buf.String(), "[WARNING]") || !strings.Contains(buf.String(), "luxos user passwd bob") {
		t.Errorf("output does not warn about bob: %s", buf.String())
	}
}

func TestRequirePassword(t *testing.T) {
	h := userHost(t)
	ana, _ := h.Find("ana")
	if err := requirePassword(ana); err == nil || !strings.Contains(err.Error(), "luxos user passwd ana") {
		t.Errorf("err = %v", err)
	}
	if err := os.WriteFile(filepath.Join(ana.Abs, password.File), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := requirePassword(ana); err != nil {
		t.Errorf("with a password file: %v", err)
	}
	x, _ := h.Find("x")
	if err := requirePassword(x); err != nil {
		t.Errorf("non-user unit: %v", err)
	}
}

func TestUserBare(t *testing.T) {
	assertMisuse(t, func() error { return User(nil) }, "luxos user <verb> <name>")
}

func TestUserHelpFlag(t *testing.T) {
	assertHelp(t, func() error { return User([]string{"-h"}) }, "luxos user <verb> <name>")
}

func TestUserAddMissingName(t *testing.T) {
	assertMisuse(t, func() error { return userAdd(paths.Paths{}, nil) }, "missing user name", "luxos user")
}

func TestUserKeyRoutesToKey(t *testing.T) {
	assertMisuse(t, func() error { return User([]string{"key"}) }, "key add <user>")
}

func TestUserPasswordAliasRemoved(t *testing.T) {
	assertMisuse(t, func() error { return User([]string{"password", "ana"}) }, "password")
}

func mustBuiltUsers(t *testing.T, h *modules.Host) []modules.Module {
	t.Helper()
	users, err := builtUsers(h)
	if err != nil {
		t.Fatal(err)
	}
	return users
}
