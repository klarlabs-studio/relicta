package dsl

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/relicta-tech/relicta/v4/internal/cgp/policy"
	"github.com/relicta-tech/relicta/v4/internal/fileutil"
)

// LoaderOptions configures policy loading behavior.
type LoaderOptions struct {
	// IgnoreErrors continues loading even if some files fail to parse.
	IgnoreErrors bool
	// Recursive searches subdirectories for policy files.
	Recursive bool
	// Root, when set, confines reading to the repository: a directory or file that leads outside
	// it, by its path or through a symlink, fails with ErrOutsideRepository whatever
	// IgnoreErrors says. Policy directories are named by the repository's configuration.
	Root *fileutil.RootFiles
}

// ErrOutsideRepository marks a policy directory or file that leads outside the repository.
var ErrOutsideRepository = errors.New("leads outside the repository")

// LoadResult contains the outcome of loading policies.
type LoadResult struct {
	// Policies contains successfully loaded policies.
	Policies []*policy.Policy
	// Errors contains errors for files that failed to load.
	Errors []LoadError
}

// LoadError represents an error loading a specific policy file.
type LoadError struct {
	File  string
	Error error
}

// Loader loads policy files from the filesystem.
type Loader struct {
	opts LoaderOptions
}

// NewLoader creates a new policy loader with the given options.
func NewLoader(opts LoaderOptions) *Loader {
	return &Loader{opts: opts}
}

// LoadDir loads all policy files from a directory.
func (l *Loader) LoadDir(dir string) (*LoadResult, error) {
	result := &LoadResult{
		Policies: make([]*policy.Policy, 0),
		Errors:   make([]LoadError, 0),
	}

	files, err := l.policyFiles(dir)
	if err != nil || files == nil {
		return result, err
	}

	// Load each file
	for _, file := range files {
		pol, err := l.LoadFile(file)
		if err != nil {
			if errors.Is(err, ErrOutsideRepository) {
				return result, err
			}
			result.Errors = append(result.Errors, LoadError{
				File:  file,
				Error: err,
			})
			if !l.opts.IgnoreErrors {
				return result, fmt.Errorf("failed to load %s: %w", file, err)
			}
			continue
		}
		result.Policies = append(result.Policies, pol)
	}

	return result, nil
}

// policyFiles lists the policy files in dir; nil without error when dir does not exist.
func (l *Loader) policyFiles(dir string) ([]string, error) {
	fsys, base, err := l.dirFS(dir)
	if err != nil {
		return nil, err
	}

	info, err := fs.Stat(fsys, base)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to stat directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}

	files := make([]string, 0)
	if l.opts.Recursive {
		err = fs.WalkDir(fsys, base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && isPolicyFile(path) {
				sub := path
				if base != "." {
					sub = strings.TrimPrefix(path, base+"/")
				}
				files = append(files, filepath.Join(dir, filepath.FromSlash(sub)))
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("failed to walk directory: %w", err)
		}
		return files, nil
	}

	entries, err := fs.ReadDir(fsys, base)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && isPolicyFile(entry.Name()) {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}
	return files, nil
}

// dirFS returns the file system to list dir in and dir's name there: the repository root when
// one is set, refusing a dir that leads outside it, or the operating system otherwise.
func (l *Loader) dirFS(dir string) (fs.FS, string, error) {
	if l.opts.Root == nil {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, "", err
		}
		return os.DirFS(filepath.Dir(abs)), filepath.Base(abs), nil
	}
	if l.opts.Root.Escapes(dir) {
		return nil, "", fmt.Errorf("policy directory %s %w %s", dir, ErrOutsideRepository, l.opts.Root.Dir())
	}
	rel, err := l.opts.Root.Rel(dir)
	if err != nil {
		return nil, "", fmt.Errorf("policy directory %s %w %s", dir, ErrOutsideRepository, l.opts.Root.Dir())
	}
	return l.opts.Root.FS(), filepath.ToSlash(rel), nil
}

// LoadFile loads a single policy file.
func (l *Loader) LoadFile(path string) (*policy.Policy, error) {
	content, err := l.readFile(path)
	if err != nil {
		return nil, err
	}

	// Use filename (without extension) as policy name
	name := filepath.Base(path)
	name = strings.TrimSuffix(name, filepath.Ext(name))

	pol, err := Parse(string(content), name)
	if err != nil {
		return nil, err
	}

	return pol, nil
}

func (l *Loader) readFile(path string) ([]byte, error) {
	if l.opts.Root == nil {
		content, err := os.ReadFile(path) // #nosec G304 -- no repository root given: the caller's own path
		if err != nil {
			return nil, fmt.Errorf("failed to read file: %w", err)
		}
		return content, nil
	}
	if l.opts.Root.Escapes(path) {
		return nil, fmt.Errorf("policy file %s %w %s", path, ErrOutsideRepository, l.opts.Root.Dir())
	}
	content, err := l.opts.Root.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}
	return content, nil
}

// LoadString loads a policy from a string.
func (l *Loader) LoadString(source, name string) (*policy.Policy, error) {
	return Parse(source, name)
}

// isPolicyFile checks if a file is a policy file based on its extension.
func isPolicyFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".policy" || ext == ".cgp"
}

// ValidateDir validates all policy files in a directory without loading them.
func ValidateDir(dir string) ([]LoadError, error) {
	loader := NewLoader(LoaderOptions{IgnoreErrors: true})
	result, err := loader.LoadDir(dir)
	if err != nil {
		return nil, err
	}
	return result.Errors, nil
}

// ValidateFile validates a single policy file.
func ValidateFile(path string) error {
	loader := NewLoader(LoaderOptions{})
	_, err := loader.LoadFile(path)
	return err
}

// ValidateString validates a policy DSL string.
func ValidateString(source string) error {
	_, err := Parse(source, "validation")
	return err
}

// MustLoadDir loads policies from a directory or panics.
// This is useful for tests.
func MustLoadDir(dir string) []*policy.Policy {
	loader := NewLoader(LoaderOptions{})
	result, err := loader.LoadDir(dir)
	if err != nil {
		panic(fmt.Sprintf("failed to load policies from %s: %v", dir, err))
	}
	if len(result.Errors) > 0 {
		panic(fmt.Sprintf("failed to load some policies: %v", result.Errors))
	}
	return result.Policies
}

// MustLoadFile loads a single policy file or panics.
// This is useful for tests.
func MustLoadFile(path string) *policy.Policy {
	loader := NewLoader(LoaderOptions{})
	pol, err := loader.LoadFile(path)
	if err != nil {
		panic(fmt.Sprintf("failed to load policy from %s: %v", path, err))
	}
	return pol
}

// DefaultPolicyDir returns the default policy directory path.
func DefaultPolicyDir() string {
	return ".relicta/policies"
}

// DefaultPolicyPaths returns the list of paths to search for policies.
func DefaultPolicyPaths() []string {
	return []string{
		".relicta/policies",
		".github/relicta/policies",
		"policies",
	}
}
