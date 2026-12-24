package updater

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// InstallAndRestart stages the verified release beside the current install,
// so both renames stay on the same filesystem even when the cache does not.
func InstallAndRestart(replacement string, quit func()) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	target := exe
	if runtime.GOOS == "darwin" {
		target = filepath.Dir(filepath.Dir(filepath.Dir(exe)))
		if !strings.HasSuffix(target, ".app") || filepath.Join(target, "Contents", "MacOS", "CursorBridge") != exe {
			return fmt.Errorf("expected CursorBridge.app bundle")
		}
	}
	err = replaceAndLaunch(target, replacement, func() error {
		attr, err := detachedProcessAttr()
		if err != nil {
			return err
		}
		cmd := exec.Command(exe)
		cmd.SysProcAttr = attr
		if err = cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait()
		return nil
	})
	if err != nil {
		return err
	}
	if quit != nil {
		quit()
	}
	return nil
}

func replaceAndLaunch(target, source string, launch func() error) error {
	parent := filepath.Dir(target)
	stage, err := os.MkdirTemp(parent, ".cursorbridge-update-")
	if err != nil {
		return err
	}
	// Keep the old copy available if rollback itself fails.
	clean := true
	defer func() {
		if clean {
			_ = os.RemoveAll(stage)
		}
	}()
	next := filepath.Join(stage, "new")
	old := filepath.Join(stage, "previous")
	st, err := os.Stat(source)
	if err != nil {
		return err
	}
	if st.IsDir() {
		if err = os.CopyFS(next, os.DirFS(source)); err != nil {
			return err
		}
		if _, err = os.Stat(filepath.Join(next, "Contents", "MacOS", "CursorBridge")); err != nil {
			return err
		}
	} else {
		if !st.Mode().IsRegular() || st.Size() == 0 {
			return errors.New("empty or invalid replacement")
		}
		input, err := os.Open(source)
		if err != nil {
			return err
		}
		defer input.Close()
		output, err := os.OpenFile(next, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(output, input)
		if err = output.Close(); err != nil {
			return err
		}
		if copyErr != nil {
			return copyErr
		}
		if err = os.Chmod(next, 0755); err != nil {
			return err
		}
	}
	if err = os.Rename(target, old); err != nil {
		return err
	}
	if err = os.Rename(next, target); err == nil {
		if err = launch(); err == nil {
			return nil
		}
		if moveErr := os.Rename(target, next); moveErr != nil {
			clean = false
			return fmt.Errorf("restart failed: %w; previous install retained at %s", err, old)
		}
	}
	if restoreErr := os.Rename(old, target); restoreErr != nil {
		clean = false
		return fmt.Errorf("rollback failed: %w; previous install retained at %s", restoreErr, old)
	}
	return err
}
