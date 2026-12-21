// Package userdir locates wh's per-user directory, ~/.config/wormhole, and
// writes files there that only the user can read.
package userdir

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// TokenFile is the file `wh get token --save` writes and the --token flag
// falls back to.
const TokenFile = "token"

// configDir returns ~/.config/wormhole. It doesn't create it.
func configDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}

	return filepath.Join(home, ".config", "wormhole"), nil
}

// Path returns the path of name inside configDir.
func Path(name string) (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, name), nil
}

// Ensure creates configDir (mode 0700) if needed and refuses a directory other
// users can write to, since they could replace files in it.
func Ensure() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create %s: %w", dir, err)
	}

	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("check %s: %w", dir, err)
	}

	if info.Mode().Perm()&0o022 != 0 {
		return "", fmt.Errorf("%s is writable by other users; run `chmod go-w %s`", dir, dir)
	}

	return dir, nil
}

// WriteSecret writes data to name inside configDir, readable only by the user. It
// writes a temporary file (os.CreateTemp makes it 0600) and renames it into
// place, so a crash never leaves a half-written file.
func WriteSecret(name string, data []byte) (string, error) {
	dir, err := Ensure()
	if err != nil {
		return "", err
	}

	f, err := os.CreateTemp(dir, "."+name+"-*")
	if err != nil {
		return "", fmt.Errorf("create temporary file in %s: %w", dir, err)
	}

	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }() // no-op once renamed

	_, err = f.Write(data)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return "", fmt.Errorf("write %s: %w", tmp, err)
	}

	path := filepath.Join(dir, name)
	if err := os.Rename(tmp, path); err != nil {
		return "", fmt.Errorf("save %s: %w", path, err)
	}

	return path, nil
}
