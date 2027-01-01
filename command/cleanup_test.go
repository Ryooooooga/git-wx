package command_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/command"
)

func TestWithDirCleanup(t *testing.T) {
	t.Parallel()

	t.Run("returns the result and keeps the directory on success", func(t *testing.T) {
		t.Parallel()

		dir := filepath.Join(t.TempDir(), "a", "b", "project")

		got, err := command.WithDirCleanup(dir, func() (int, error) {
			assert.DirExists(t, filepath.Dir(dir), "the parent must be created before f is called")
			assert.NoDirExists(t, dir)

			return 42, os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
		})
		require.NoError(t, err)
		assert.Equal(t, 42, got)
		assert.DirExists(t, filepath.Join(dir, "sub"))
	})

	t.Run("removes the directory on failure", func(t *testing.T) {
		t.Parallel()

		dir := filepath.Join(t.TempDir(), "project")

		got, err := command.WithDirCleanup(dir, func() (int, error) {
			require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "sub", "file"), []byte("x"), 0o600))

			return 42, assert.AnError
		})
		require.ErrorIs(t, err, assert.AnError)
		assert.Zero(t, got)
		assert.NoDirExists(t, dir)
		assert.DirExists(t, filepath.Dir(dir))
	})

	t.Run("returns the error when f fails without creating the directory", func(t *testing.T) {
		t.Parallel()

		dir := filepath.Join(t.TempDir(), "project")

		_, err := command.WithDirCleanup(dir, func() (struct{}, error) {
			return struct{}{}, assert.AnError
		})
		require.ErrorIs(t, err, assert.AnError)
		assert.NoDirExists(t, dir)
	})

	t.Run("fails without calling f when the directory already exists", func(t *testing.T) {
		t.Parallel()

		dir := filepath.Join(t.TempDir(), "project")
		require.NoError(t, os.Mkdir(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "file"), []byte("x"), 0o600))

		_, err := command.WithDirCleanup(dir, func() (int, error) {
			t.Fatal("f must not be called")
			return 0, nil
		})
		require.Error(t, err)
		assert.FileExists(t, filepath.Join(dir, "file"), "an existing directory must not be removed")
	})

	t.Run("fails without calling f when the path is an existing file", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "project")
		require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))

		_, err := command.WithDirCleanup(path, func() (int, error) {
			t.Fatal("f must not be called")
			return 0, nil
		})
		require.Error(t, err)
		assert.FileExists(t, path)
	})

	t.Run("fails without calling f when the parent cannot be created", func(t *testing.T) {
		t.Parallel()

		file := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))

		_, err := command.WithDirCleanup(filepath.Join(file, "project"), func() (int, error) {
			t.Fatal("f must not be called")
			return 0, nil
		})
		require.Error(t, err)
	})

	t.Run("removes the parents it created on failure", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(root, "github.com"), 0o755))
		dir := filepath.Join(root, "github.com", "user", "project")

		_, err := command.WithDirCleanup(dir, func() (int, error) {
			require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o755))
			return 0, assert.AnError
		})
		require.ErrorIs(t, err, assert.AnError)
		assert.NoDirExists(t, filepath.Join(root, "github.com", "user"))
		assert.DirExists(t, filepath.Join(root, "github.com"), "an existing parent must be kept")
	})

	t.Run("keeps the parents it created on success", func(t *testing.T) {
		t.Parallel()

		dir := filepath.Join(t.TempDir(), "github.com", "user", "project")

		_, err := command.WithDirCleanup(dir, func() (int, error) {
			return 0, os.Mkdir(dir, 0o755)
		})
		require.NoError(t, err)
		assert.DirExists(t, dir)
	})

	t.Run("keeps the parents it created once they are not empty", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		dir := filepath.Join(root, "project", "feature", "foo")

		_, err := command.WithDirCleanup(dir, func() (int, error) {
			// Something else is put in a created parent meanwhile.
			require.NoError(t, os.WriteFile(filepath.Join(root, "project", "file"), nil, 0o600))
			return 0, assert.AnError
		})
		require.ErrorIs(t, err, assert.AnError)
		assert.NoDirExists(t, filepath.Join(root, "project", "feature"))
		assert.FileExists(t, filepath.Join(root, "project", "file"))
	})
}
