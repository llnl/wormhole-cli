package userdir

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConfigDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	dir, err := configDir()
	if assert.NoError(t, err) {
		assert.Equal(t, filepath.Join(home, ".config", "wormhole"), dir)
	}

	assert.NoDirExists(t, dir, "Dir must not create the directory")
}

func TestWriteSecret(t *testing.T) {
	t.Run("creates the directory 0700 and the file 0600", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		path, err := WriteSecret(TokenFile, []byte("secret\n"))
		if !assert.NoError(t, err) {
			return
		}

		data, _ := os.ReadFile(path)
		assert.Equal(t, "secret\n", string(data))

		info, _ := os.Stat(path)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

		dirInfo, _ := os.Stat(filepath.Dir(path))
		assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())

		leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".token-*"))
		assert.Empty(t, leftovers, "temporary file removed")
	})

	t.Run("replaces an existing file", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		_, _ = WriteSecret(TokenFile, []byte("old\n"))
		path, err := WriteSecret(TokenFile, []byte("new\n"))
		if assert.NoError(t, err) {
			data, _ := os.ReadFile(path)
			assert.Equal(t, "new\n", string(data))
		}
	})

	t.Run("keeps an existing 0755 directory", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		dir := filepath.Join(home, ".config", "wormhole")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}

		_, err := WriteSecret(TokenFile, []byte("x\n"))
		assert.NoError(t, err)
	})

	t.Run("refuses a directory others can write to", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		dir := filepath.Join(home, ".config", "wormhole")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.Chmod(dir, 0o777); err != nil { //nolint:gosec // the point of the test
			t.Fatal(err)
		}

		_, err := WriteSecret(TokenFile, []byte("x\n"))
		assert.ErrorContains(t, err, "writable by other users")
		assert.NoFileExists(t, filepath.Join(dir, TokenFile))
	})
}
