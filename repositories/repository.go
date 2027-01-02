package repositories

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Ryooooooga/git-wx/utils/opt"
)

const defaultHost string = "github.com"

type Repository struct {
	ProjectDir string
	Host       string
	User       string
	Project    string
	// URL is the URL given explicitly, or none.
	URL opt.Opt[string]
}

func newRepository(rootDir string, host string, user string, project string, url opt.Opt[string]) *Repository {
	return &Repository{
		ProjectDir: path.Join(rootDir, host, user, project),
		Host:       host,
		User:       user,
		Project:    project,
		URL:        url,
	}
}

func Parse(rootDir string, input string, defaultUser func() (string, error)) (*Repository, error) {
	if strings.Contains(input, "://") {
		return parseFromURL(rootDir, input, input)
	}
	if authority, path, ok := strings.Cut(input, ":"); ok {
		return parseFromSCPLikeURL(rootDir, authority, path, input)
	}

	// Parse `<host>/<user>/<project>|<user>/<project>|<project>`.

	switch segments := strings.Split(input, "/"); len(segments) {
	case 1:
		user, err := defaultUser()
		if err != nil {
			return nil, err
		}
		return newRepository(rootDir, defaultHost, user, segments[0], opt.None[string]()), nil
	case 2:
		return newRepository(rootDir, defaultHost, segments[0], segments[1], opt.None[string]()), nil
	case 3:
		return newRepository(rootDir, segments[0], segments[1], segments[2], opt.None[string]()), nil
	default:
		return nil, fmt.Errorf("invalid repository: %s", input)
	}
}

func parseFromURL(rootDir string, rawURL string, input string) (*Repository, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid repository URL %s: %w", input, err)
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("repository URL has no host %s", input)
	}

	segments := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(segments) != 2 {
		return nil, fmt.Errorf("cannot parse repository URL %s", input)
	}

	user := segments[0]
	project := strings.TrimSuffix(segments[1], ".git")
	return newRepository(rootDir, u.Hostname(), user, project, opt.Some(input)), nil
}

// parseFromSCPLikeURL parse scp-like `[<login>@]<host>:<user>/<project>`.
func parseFromSCPLikeURL(rootDir string, authority string, path string, input string) (*Repository, error) {
	if strings.Contains(authority, "/") {
		return nil, fmt.Errorf("invalid repository: %s", input)
	}
	return parseFromURL(rootDir, fmt.Sprintf("ssh://%s/%s", authority, path), input)
}

// BareDirName is the name of the bare repository in the project directory. A branch cannot be
// named after it, as no component of a ref name begins with a dot.
const BareDirName = ".bare"

func (r *Repository) Name() string {
	return fmt.Sprintf("%s/%s/%s", r.Host, r.User, r.Project)
}

func (r *Repository) BareDir() string {
	return path.Join(r.ProjectDir, BareDirName)
}

func (r *Repository) WorktreeDir(worktree string) string {
	return path.Join(r.ProjectDir, worktree)
}

func (r *Repository) RemoteURL(ssh bool) string {
	if url, ok := r.URL.Unwrap(); ok {
		return url
	}

	if ssh {
		return fmt.Sprintf("ssh://git@%s/%s/%s.git", r.Host, r.User, r.Project)
	}
	return fmt.Sprintf("https://%s/%s/%s", r.Host, r.User, r.Project)
}

// List returns the repositories under rootDir, which are the project directories
// `<host>/<user>/<project>` that have the bare repository `.bare`, sorted by name.
func List(rootDir string) ([]*Repository, error) {
	bareDirs, err := filepath.Glob(filepath.Join(globEscape(rootDir), "*", "*", "*", BareDirName))
	if err != nil {
		return nil, err
	}

	repos := []*Repository{}
	for _, bareDir := range bareDirs {
		projectDir := filepath.Dir(bareDir)
		project := filepath.Base(projectDir)
		if info, err := os.Stat(bareDir); err != nil || !info.IsDir() {
			continue
		}

		user := filepath.Dir(projectDir)
		host := filepath.Dir(user)
		repos = append(repos, newRepository(rootDir, filepath.Base(host), filepath.Base(user), project, opt.None[string]()))
	}

	// Glob sorts by path, which is not the order of names: `a-b/x` comes before `a/x`.
	slices.SortFunc(repos, func(a, b *Repository) int { return strings.Compare(a.Name(), b.Name()) })

	return repos, nil
}

// globEscape escapes the characters that filepath.Match treats as special.
func globEscape(path string) string {
	return globReplacer.Replace(path)
}

var globReplacer = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`)

// FromDir returns the repository whose project directory is dir or contains dir, such as one of its
// worktrees. Both paths must be absolute and cleaned in the same way, such as with symlinks
// resolved.
func FromDir(rootDir string, dir string) (*Repository, error) {
	rel, err := filepath.Rel(rootDir, dir)
	if err != nil {
		return nil, fmt.Errorf("%s is not in %s: %w", dir, rootDir, err)
	}

	// Look for `<host>/<user>/<project>` under the root directory.
	segments := strings.Split(filepath.ToSlash(rel), "/")
	if len(segments) < 3 || slices.Contains(segments[:3], "..") || segments[0] == "." {
		return nil, fmt.Errorf("%s is not in a repository under %s", dir, rootDir)
	}

	return newRepository(rootDir, segments[0], segments[1], segments[2], opt.None[string]()), nil
}
