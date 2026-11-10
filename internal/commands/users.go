package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/DeprecatedLuar/luxos/internal/config"
	"github.com/DeprecatedLuar/luxos/internal/modules"
	"github.com/DeprecatedLuar/luxos/internal/password"
	"github.com/DeprecatedLuar/luxos/internal/ui"
)

// keyOwnerUID is the uid that must own the stored user keys.
const keyOwnerUID = 0

// syncUsers restores the vendored files of users, the user units in the build.
func syncUsers(out *ui.Progress, users []modules.Module) error {
	out.Printf("Syncing user units...\n")
	for _, m := range users {
		changes, err := config.SyncUser(m.Abs)
		if err != nil {
			return err
		}
		for _, c := range changes {
			line := filepath.Join(m.Path, c.Path)
			if c.Action == config.ActionCreated {
				out.Changef("created: %s", line)
			} else {
				out.Warnf("%s: %s", c.Action, line)
			}
		}
	}
	return out.Err()
}

// checkPasswords runs the password preflight on users, the user units in the
// build. A failing user is a warning; it fails only when no user can log in,
// reporting every user first.
func checkPasswords(out *ui.Progress, users []modules.Module, keysDir string, uid int) error {
	out.Printf("Checking user passwords...\n")
	var failures []error
	for _, m := range users {
		if err := password.Check(m.Abs, keysDir, m.Name, uid); err != nil {
			failures = append(failures, err)
		}
	}
	if len(failures) > 0 && len(failures) == len(users) {
		for _, err := range failures {
			out.Errf("%s", err)
		}
		return fmt.Errorf("user passwords: no user can log in")
	}
	for _, err := range failures {
		out.Warnf("%s", err)
	}
	return out.Err()
}

// builtUsers returns every user unit the host builds, selected or pulled in
// through luxos.modules.
func builtUsers(h *modules.Host) ([]modules.Module, error) {
	built, err := h.Built()
	if err != nil {
		return nil, err
	}
	var users []modules.Module
	for _, m := range built {
		if m.Role() == modules.RoleUser {
			users = append(users, m)
		}
	}
	return users, nil
}

// requirePassword fails when m is a user unit without a password file.
func requirePassword(m modules.Module) error {
	if m.Role() != modules.RoleUser {
		return nil
	}
	return password.RequireFile(m.Abs, m.Name)
}

// findUserUnit finds the user unit called name in the shared tree at
// modulesDir, which needs no host: a user is never shadowed. ok is false,
// without an error, when the tree does not exist or holds no such user.
func findUserUnit(modulesDir, name string) (modules.Module, bool, error) {
	if _, err := os.Stat(modulesDir); os.IsNotExist(err) {
		return modules.Module{}, false, nil
	} else if err != nil {
		return modules.Module{}, false, err
	}
	ms, _, err := modules.Walk(modulesDir, "", "")
	if err != nil {
		return modules.Module{}, false, err
	}
	return modules.FindUser(ms, name)
}
