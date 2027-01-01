package repositories_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/repositories"
	"github.com/Ryooooooga/git-wx/utils/opt"
)

const testRootDir string = "/root"

func defaultUser() (string, error) {
	return "me", nil
}

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  *repositories.Repository
	}{
		{
			name:  "project",
			input: "project",
			want: &repositories.Repository{
				ProjectDir: "/root/github.com/me/project",
				Host:       "github.com",
				User:       "me",
				Project:    "project",
				URL:        opt.None[string](),
			},
		},
		{
			name:  "user/project",
			input: "user/project",
			want: &repositories.Repository{
				ProjectDir: "/root/github.com/user/project",
				Host:       "github.com",
				User:       "user",
				Project:    "project",
				URL:        opt.None[string](),
			},
		},
		{
			name:  "host/user/project",
			input: "gitlab.com/user/project",
			want: &repositories.Repository{
				ProjectDir: "/root/gitlab.com/user/project",
				Host:       "gitlab.com",
				User:       "user",
				Project:    "project",
				URL:        opt.None[string](),
			},
		},
		{
			name:  "https URL",
			input: "https://github.com/user/project",
			want: &repositories.Repository{
				ProjectDir: "/root/github.com/user/project",
				Host:       "github.com",
				User:       "user",
				Project:    "project",
				URL:        opt.Some("https://github.com/user/project"),
			},
		},
		{
			name:  "https URL with .git",
			input: "https://github.com/user/project.git",
			want: &repositories.Repository{
				ProjectDir: "/root/github.com/user/project",
				Host:       "github.com",
				User:       "user",
				Project:    "project",
				URL:        opt.Some("https://github.com/user/project.git"),
			},
		},
		{
			name:  "ssh URL with login and port",
			input: "ssh://git@example.com:2222/user/project.git",
			want: &repositories.Repository{
				ProjectDir: "/root/example.com/user/project",
				Host:       "example.com",
				User:       "user",
				Project:    "project",
				URL:        opt.Some("ssh://git@example.com:2222/user/project.git"),
			},
		},
		{
			name:  "scp-like URL",
			input: "git@github.com:user/project.git",
			want: &repositories.Repository{
				ProjectDir: "/root/github.com/user/project",
				Host:       "github.com",
				User:       "user",
				Project:    "project",
				URL:        opt.Some("git@github.com:user/project.git"),
			},
		},
		{
			name:  "scp-like URL without login",
			input: "github.com:user/project",
			want: &repositories.Repository{
				ProjectDir: "/root/github.com/user/project",
				Host:       "github.com",
				User:       "user",
				Project:    "project",
				URL:        opt.Some("github.com:user/project"),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := repositories.Parse(testRootDir, tt.input, defaultUser)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{name: "too many segments", input: "a/b/c/d"},
		{name: "URL without host", input: "file:///user/project"},
		{name: "URL with only port", input: "ssh://:22/user/project"},
		{name: "URL with too few path segments", input: "https://github.com/project"},
		{name: "URL with too many path segments", input: "https://github.com/a/b/c"},
		{name: "invalid URL", input: "https://github.com/%zz/project"},
		{name: "scp-like URL with slash in authority", input: "github.com/user:project"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := repositories.Parse(testRootDir, tt.input, defaultUser)
			require.Error(t, err)
			assert.Nil(t, got)
		})
	}
}

func TestParseDefaultUserError(t *testing.T) {
	t.Parallel()

	wantErr := assert.AnError

	got, err := repositories.Parse(testRootDir, "project", func() (string, error) {
		return "", wantErr
	})
	require.ErrorIs(t, err, wantErr)
	assert.Nil(t, got)
}

func TestParseDoesNotCallDefaultUserUnlessNeeded(t *testing.T) {
	t.Parallel()

	_, err := repositories.Parse(testRootDir, "user/project", func() (string, error) {
		t.Fatal("defaultUser must not be called")
		return "", nil
	})
	require.NoError(t, err)
}

func TestRepositoryDirs(t *testing.T) {
	t.Parallel()

	repo, err := repositories.Parse(testRootDir, "user/project", defaultUser)
	require.NoError(t, err)

	assert.Equal(t, "/root/github.com/user/project/project.git", repo.BareDir())
	assert.Equal(t, "/root/github.com/user/project/main", repo.WorktreeDir("main"))
	assert.Equal(t, "/root/github.com/user/project/feature/foo", repo.WorktreeDir("feature/foo"))
}

func TestRepositoryName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "project", input: "project", want: "github.com/me/project"},
		{name: "user/project", input: "user/project", want: "github.com/user/project"},
		{name: "host/user/project", input: "gitlab.com/user/project", want: "gitlab.com/user/project"},
		{name: "https URL with .git", input: "https://github.com/user/project.git", want: "github.com/user/project"},
		{name: "ssh URL with port", input: "ssh://git@example.com:2222/user/project.git", want: "example.com/user/project"},
		{name: "scp-like URL", input: "git@github.com:user/project.git", want: "github.com/user/project"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo, err := repositories.Parse(testRootDir, tt.input, defaultUser)
			require.NoError(t, err)
			assert.Equal(t, tt.want, repo.Name())
		})
	}
}

func TestRepositoryRemoteURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		ssh   bool
		want  string
	}{
		{
			name:  "shorthand over https",
			input: "user/project",
			ssh:   false,
			want:  "https://github.com/user/project",
		},
		{
			name:  "shorthand over ssh",
			input: "gitlab.com/user/project",
			ssh:   true,
			want:  "ssh://git@gitlab.com/user/project.git",
		},
		{
			name:  "explicit URL ignores ssh=false",
			input: "git@github.com:user/project.git",
			ssh:   false,
			want:  "git@github.com:user/project.git",
		},
		{
			name:  "explicit URL keeps port",
			input: "ssh://git@example.com:2222/user/project.git",
			ssh:   false,
			want:  "ssh://git@example.com:2222/user/project.git",
		},
		{
			name:  "explicit URL ignores ssh=true",
			input: "https://github.com/user/project.git",
			ssh:   true,
			want:  "https://github.com/user/project.git",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo, err := repositories.Parse(testRootDir, tt.input, defaultUser)
			require.NoError(t, err)
			assert.Equal(t, tt.want, repo.RemoteURL(tt.ssh))
		})
	}
}

func TestFromDir(t *testing.T) {
	t.Parallel()

	want := &repositories.Repository{
		ProjectDir: "/root/github.com/user/project",
		Host:       "github.com",
		User:       "user",
		Project:    "project",
		URL:        opt.None[string](),
	}

	tests := []struct {
		name string
		dir  string
	}{
		{name: "project directory", dir: "/root/github.com/user/project"},
		{name: "bare directory", dir: "/root/github.com/user/project/project.git"},
		{name: "worktree", dir: "/root/github.com/user/project/main"},
		{name: "nested worktree", dir: "/root/github.com/user/project/feature/foo/src"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := repositories.FromDir(testRootDir, tt.dir)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

func TestFromDirErrors(t *testing.T) {
	t.Parallel()

	for _, dir := range []string{
		"/root",
		"/root/github.com",
		"/root/github.com/user",
		"/",
		"/other/github.com/user/project",
		"/rootx/github.com/user/project",
	} {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()

			got, err := repositories.FromDir(testRootDir, dir)
			require.Error(t, err)
			assert.Nil(t, got)
		})
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	for _, dir := range []string{
		"github.com/user/project/project.git",
		"github.com/user/project/main",
		"github.com/user-2/project/project.git",
		"github.com/other/tool/tool.git",
		"example.com/user/project/project.git",
		// Not repositories: no bare repository, a bare repository of another name, too shallow or
		// too deep.
		"github.com/user/empty/main",
		"github.com/user/renamed/other.git",
		"github.com/shallow.git",
		"github.com/user/project/main/deep.git",
	} {
		require.NoError(t, os.MkdirAll(filepath.Join(rootDir, dir), 0o755))
	}
	// A file is not a bare repository.
	require.NoError(t, os.MkdirAll(filepath.Join(rootDir, "github.com", "user", "file"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(rootDir, "github.com", "user", "file", "file.git"), nil, 0o600))

	repos, err := repositories.List(rootDir)
	require.NoError(t, err)

	names := make([]string, 0, len(repos))
	for _, repo := range repos {
		names = append(names, repo.Name())
	}
	assert.Equal(t, []string{
		"example.com/user/project",
		"github.com/other/tool",
		"github.com/user-2/project",
		"github.com/user/project",
	}, names)
	assert.Equal(t, filepath.Join(rootDir, "example.com", "user", "project"), repos[0].ProjectDir)
}

func TestListEscapesRootDir(t *testing.T) {
	t.Parallel()

	rootDir := filepath.Join(t.TempDir(), "[dev]*")
	require.NoError(t, os.MkdirAll(filepath.Join(rootDir, "github.com", "user", "project", "project.git"), 0o755))

	repos, err := repositories.List(rootDir)
	require.NoError(t, err)
	require.Len(t, repos, 1)
	assert.Equal(t, "github.com/user/project", repos[0].Name())
}

func TestListMissingRootDir(t *testing.T) {
	t.Parallel()

	repos, err := repositories.List(filepath.Join(t.TempDir(), "missing"))
	require.NoError(t, err)
	assert.Empty(t, repos)
}
