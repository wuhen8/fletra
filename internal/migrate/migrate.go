package migrate

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wuhen8/fletra/internal/model"
)

// legacyAppName is the application name used by MySSH through 0.1.146.
// Fletra keeps the old data directory when the user upgrades, so hosts,
// credentials and window state do not disappear after the rename.
const legacyAppName = "MySSH"

// LegacyUserData copies the old MySSH data directory into the new
// Fletra directory. It only runs when the new directory is empty; an existing
// Fletra profile is never overwritten.
func LegacyUserData(newDir string) error {
	oldDir, err := LegacyUserDataDir()
	if err != nil {
		return err
	}
	return LegacyUserDataFrom(oldDir, newDir)
}

func LegacyUserDataDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, legacyAppName), nil
}

func LegacyUserDataFrom(oldDir, newDir string) error {
	oldDir = strings.TrimSpace(oldDir)
	newDir = strings.TrimSpace(newDir)
	if oldDir == "" || newDir == "" {
		return nil
	}
	oldDir = filepath.Clean(oldDir)
	newDir = filepath.Clean(newDir)
	if samePath(oldDir, newDir) {
		return nil
	}
	info, err := os.Stat(oldDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat legacy data directory: %w", err)
	}
	if !info.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(newDir)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read new data directory: %w", err)
	}
	if len(entries) > 0 {
		if _, err := os.Stat(filepath.Join(newDir, "config.json")); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("stat new config: %w", err)
		}
		// A previous failed launch may have created only logs/ or a
		// .DS_Store. Merge the old profile without overwriting anything.
		if err := copyTree(oldDir, newDir, true); err != nil {
			return fmt.Errorf("merge legacy data: %w", err)
		}
		return nil
	}

	parent := filepath.Dir(newDir)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return fmt.Errorf("create data parent directory: %w", err)
	}
	staging, err := os.MkdirTemp(parent, ".fletra-migrate-*")
	if err != nil {
		return fmt.Errorf("create migration staging directory: %w", err)
	}
	defer os.RemoveAll(staging)

	if err := copyTree(oldDir, staging, false); err != nil {
		return fmt.Errorf("copy legacy data: %w", err)
	}
	// PathUserData creates newDir before this runs. Removing the empty
	// directory lets us publish the complete staging tree with one rename.
	if err := os.Remove(newDir); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove empty data directory: %w", err)
	}
	if err := os.Rename(staging, newDir); err != nil {
		return fmt.Errorf("publish migrated data: %w", err)
	}
	return nil
}

// LegacyFlowInputs rewrites only input paths that lived inside the
// old MySSH data directory. User files elsewhere are left untouched.
func LegacyFlowInputs(flows []model.OrchestrationConfig, newDir string) bool {
	oldDir, err := LegacyUserDataDir()
	if err != nil || strings.TrimSpace(oldDir) == "" {
		return false
	}
	oldDir = filepath.Clean(oldDir)
	newDir = filepath.Clean(newDir)
	if samePath(oldDir, newDir) {
		return false
	}
	changed := false
	for i := range flows {
		for j, input := range flows[i].InputFiles {
			rel, ok := relativeInside(oldDir, input)
			if !ok {
				continue
			}
			flows[i].InputFiles[j] = filepath.Join(newDir, rel)
			changed = true
		}
	}
	return changed
}

func relativeInside(root, target string) (string, bool) {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(target) == "" {
		return "", false
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

func samePath(a, b string) bool {
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA == nil && errB == nil {
		return filepath.Clean(aa) == filepath.Clean(bb)
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func copyTree(src, dst string, skipExisting bool) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		// Do not follow symlinks out of the data directory.
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if skipExisting {
			if _, err := os.Stat(target); err == nil {
				return nil
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
		if err != nil {
			if skipExisting && os.IsExist(err) {
				return nil
			}
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}
