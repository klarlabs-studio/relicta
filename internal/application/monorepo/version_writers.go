// Package monorepo provides application services for multi-package versioning.
package monorepo

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/relicta-tech/relicta/v4/internal/domain/monorepo"
	"github.com/relicta-tech/relicta/v4/internal/domain/version"
	"github.com/relicta-tech/relicta/v4/internal/fileutil"
)

// VersionWriterRegistry provides access to version file writers by package type.
type VersionWriterRegistry struct {
	writers map[monorepo.PackageType]monorepo.VersionFileWriter
}

// NewVersionWriterRegistry creates a registry with all built-in writers, not bound to a
// repository: each writer confines its file access to the directory of the file it opens.
// Production code goes through CompositeVersionWriter, which binds the writers to the
// repository root.
func NewVersionWriterRegistry() *VersionWriterRegistry {
	return newVersionWriterRegistry(nil)
}

// newVersionWriterRegistry creates the writers with their file access going through files.
func newVersionWriterRegistry(files manifestFiles) *VersionWriterRegistry {
	a := fileAccess{files: files}
	return &VersionWriterRegistry{
		writers: map[monorepo.PackageType]monorepo.VersionFileWriter{
			monorepo.PackageTypeNPM:       &NPMVersionWriter{a},
			monorepo.PackageTypeCargo:     &CargoVersionWriter{a},
			monorepo.PackageTypePython:    &PythonVersionWriter{a},
			monorepo.PackageTypeGoModule:  &GoModuleVersionWriter{a},
			monorepo.PackageTypeMaven:     &MavenVersionWriter{a},
			monorepo.PackageTypeGradle:    &GradleVersionWriter{a},
			monorepo.PackageTypeComposer:  &ComposerVersionWriter{a},
			monorepo.PackageTypeGem:       &GemVersionWriter{a},
			monorepo.PackageTypeNuGet:     &NuGetVersionWriter{a},
			monorepo.PackageTypeDirectory: &DirectoryVersionWriter{a},
		},
	}
}

// GetWriter returns the writer for a package type.
func (r *VersionWriterRegistry) GetWriter(pkgType monorepo.PackageType) (monorepo.VersionFileWriter, bool) {
	w, ok := r.writers[pkgType]
	return w, ok
}

// -------------------------------------------------------------------
// NPM Version Writer (package.json)
// -------------------------------------------------------------------

// NPMVersionWriter handles versioning for NPM packages.
type NPMVersionWriter struct{ fileAccess }

// CanHandle returns true for NPM packages.
func (w *NPMVersionWriter) CanHandle(pkgType monorepo.PackageType) bool {
	return pkgType == monorepo.PackageTypeNPM
}

// ReadVersion reads the version from package.json.
func (w *NPMVersionWriter) ReadVersion(ctx context.Context, pkgPath string) (string, error) {
	pkgJSONPath := filepath.Join(pkgPath, "package.json")
	data, err := w.readFile(pkgJSONPath)
	if err != nil {
		return "", fmt.Errorf("reading package.json: %w", err)
	}

	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return "", fmt.Errorf("parsing package.json: %w", err)
	}

	return pkg.Version, nil
}

// WriteVersion updates the version in package.json.
func (w *NPMVersionWriter) WriteVersion(ctx context.Context, pkgPath, ver string) error {
	pkgJSONPath := filepath.Join(pkgPath, "package.json")
	data, err := w.readFile(pkgJSONPath)
	if err != nil {
		return fmt.Errorf("reading package.json: %w", err)
	}

	output, err := setJSONStringField(data, "version", ver)
	if err != nil {
		return fmt.Errorf("updating package.json: %w", err)
	}

	if err := w.writePreservingMode(pkgJSONPath, output); err != nil {
		return fmt.Errorf("writing package.json: %w", err)
	}

	return nil
}

// Files returns the files that will be modified.
func (w *NPMVersionWriter) Files(pkgPath string) []string {
	return []string{filepath.Join(pkgPath, "package.json")}
}

// -------------------------------------------------------------------
// Cargo Version Writer (Cargo.toml)
// -------------------------------------------------------------------

// CargoVersionWriter handles versioning for Rust/Cargo packages.
type CargoVersionWriter struct{ fileAccess }

// CanHandle returns true for Cargo packages.
func (w *CargoVersionWriter) CanHandle(pkgType monorepo.PackageType) bool {
	return pkgType == monorepo.PackageTypeCargo
}

// ReadVersion reads the version from Cargo.toml.
func (w *CargoVersionWriter) ReadVersion(ctx context.Context, pkgPath string) (string, error) {
	cargoPath := filepath.Join(pkgPath, "Cargo.toml")
	data, err := w.readFile(cargoPath)
	if err != nil {
		return "", fmt.Errorf("reading Cargo.toml: %w", err)
	}

	// Simple regex for version in [package] section
	re := regexp.MustCompile(`(?m)^\s*version\s*=\s*"([^"]+)"`)
	matches := re.FindSubmatch(data)
	if len(matches) < 2 {
		return "", fmt.Errorf("version not found in Cargo.toml")
	}

	return string(matches[1]), nil
}

// WriteVersion updates the version in Cargo.toml.
func (w *CargoVersionWriter) WriteVersion(ctx context.Context, pkgPath, ver string) error {
	cargoPath := filepath.Join(pkgPath, "Cargo.toml")
	data, err := w.readFile(cargoPath)
	if err != nil {
		return fmt.Errorf("reading Cargo.toml: %w", err)
	}

	// [package] only. The pattern this replaces matched any line beginning with `version =`,
	// which includes a dependency declared as its own table, and wrote the package's version
	// over the dependency's.
	newData, ok := setTOMLTableValue(data, "package", "version", ver)
	if !ok {
		return fmt.Errorf("no version under [package] in %s", cargoPath)
	}

	if err := w.writePreservingMode(cargoPath, newData); err != nil {
		return fmt.Errorf("writing Cargo.toml: %w", err)
	}

	return nil
}

// Files returns the files that will be modified.
func (w *CargoVersionWriter) Files(pkgPath string) []string {
	return []string{filepath.Join(pkgPath, "Cargo.toml")}
}

// -------------------------------------------------------------------
// Python Version Writer (pyproject.toml, setup.py, __version__.py)
// -------------------------------------------------------------------

// PythonVersionWriter handles versioning for Python packages.
type PythonVersionWriter struct{ fileAccess }

// CanHandle returns true for Python packages.
func (w *PythonVersionWriter) CanHandle(pkgType monorepo.PackageType) bool {
	return pkgType == monorepo.PackageTypePython
}

// ReadVersion reads the version from Python package files.
func (w *PythonVersionWriter) ReadVersion(ctx context.Context, pkgPath string) (string, error) {
	// Try pyproject.toml first
	pyprojectPath := filepath.Join(pkgPath, "pyproject.toml")
	if data, err := w.readFile(pyprojectPath); err == nil {
		re := regexp.MustCompile(`(?m)^\s*version\s*=\s*"([^"]+)"`)
		if matches := re.FindSubmatch(data); len(matches) >= 2 {
			return string(matches[1]), nil
		}
	}

	// Try setup.py
	setupPath := filepath.Join(pkgPath, "setup.py")
	if data, err := w.readFile(setupPath); err == nil {
		re := regexp.MustCompile(`version\s*=\s*["']([^"']+)["']`)
		if matches := re.FindSubmatch(data); len(matches) >= 2 {
			return string(matches[1]), nil
		}
	}

	// Try __version__.py
	versionPath := filepath.Join(pkgPath, "__version__.py")
	if data, err := w.readFile(versionPath); err == nil {
		re := regexp.MustCompile(`__version__\s*=\s*["']([^"']+)["']`)
		if matches := re.FindSubmatch(data); len(matches) >= 2 {
			return string(matches[1]), nil
		}
	}

	return "", fmt.Errorf("version not found in Python package files")
}

// WriteVersion updates the version in Python package files.
func (w *PythonVersionWriter) WriteVersion(ctx context.Context, pkgPath, ver string) error {
	var wrote bool

	// Update pyproject.toml if exists
	// [project] is the PEP 621 home for the version; [tool.poetry] is Poetry's. Both are
	// scoped, so a version pinned under [tool.poetry.dependencies] is left alone.
	pyprojectPath := filepath.Join(pkgPath, "pyproject.toml")
	if data, err := w.readFile(pyprojectPath); err == nil {
		for _, table := range []string{"project", "tool.poetry"} {
			newData, ok := setTOMLTableValue(data, table, "version", ver)
			if !ok {
				continue
			}
			if err := w.writePreservingMode(pyprojectPath, newData); err != nil {
				return fmt.Errorf("writing pyproject.toml: %w", err)
			}
			wrote = true
			break
		}
	}

	// Update setup.py if exists
	setupPath := filepath.Join(pkgPath, "setup.py")
	if data, err := w.readFile(setupPath); err == nil {
		re := regexp.MustCompile(`(version\s*=\s*)["'][^"']+["']`)
		if re.Match(data) {
			newData := re.ReplaceAll(data, []byte(fmt.Sprintf(`${1}"%s"`, ver)))
			if err := w.writeFile(setupPath, newData, 0644); err != nil {
				return fmt.Errorf("writing setup.py: %w", err)
			}
			wrote = true
		}
	}

	// Update __version__.py if exists
	versionPath := filepath.Join(pkgPath, "__version__.py")
	if data, err := w.readFile(versionPath); err == nil {
		re := regexp.MustCompile(`(__version__\s*=\s*)["'][^"']+["']`)
		newData := re.ReplaceAll(data, []byte(fmt.Sprintf(`${1}"%s"`, ver)))
		if err := w.writeFile(versionPath, newData, 0644); err != nil {
			return fmt.Errorf("writing __version__.py: %w", err)
		}
		wrote = true
	}

	if !wrote {
		return fmt.Errorf("no Python version files found to update")
	}

	return nil
}

// Files returns the files that will be modified.
func (w *PythonVersionWriter) Files(pkgPath string) []string {
	var files []string
	for _, f := range []string{"pyproject.toml", "setup.py", "__version__.py"} {
		path := filepath.Join(pkgPath, f)
		if _, err := w.stat(path); err == nil {
			files = append(files, path)
		}
	}
	return files
}

// -------------------------------------------------------------------
// Go Module Version Writer (version.go or dedicated version file)
// -------------------------------------------------------------------

// GoModuleVersionWriter handles versioning for Go modules.
type GoModuleVersionWriter struct{ fileAccess }

// CanHandle returns true for Go modules.
func (w *GoModuleVersionWriter) CanHandle(pkgType monorepo.PackageType) bool {
	return pkgType == monorepo.PackageTypeGoModule
}

// ReadVersion reads the version from Go version file.
func (w *GoModuleVersionWriter) ReadVersion(ctx context.Context, pkgPath string) (string, error) {
	// Look for version.go or internal/version/version.go
	paths := []string{
		filepath.Join(pkgPath, "version.go"),
		filepath.Join(pkgPath, "internal", "version", "version.go"),
		filepath.Join(pkgPath, "pkg", "version", "version.go"),
	}

	for _, p := range paths {
		if data, err := w.readFile(p); err == nil {
			re := regexp.MustCompile(`(?m)^\s*(?:const\s+)?(?:Version|version)\s*(?:string\s*)?=\s*"([^"]+)"`)
			if matches := re.FindSubmatch(data); len(matches) >= 2 {
				return string(matches[1]), nil
			}
		}
	}

	return "", fmt.Errorf("version not found in Go module files")
}

// WriteVersion updates the version in Go version file.
func (w *GoModuleVersionWriter) WriteVersion(ctx context.Context, pkgPath, ver string) error {
	// Look for existing version file
	paths := []string{
		filepath.Join(pkgPath, "version.go"),
		filepath.Join(pkgPath, "internal", "version", "version.go"),
		filepath.Join(pkgPath, "pkg", "version", "version.go"),
	}

	for _, p := range paths {
		if data, err := w.readFile(p); err == nil {
			re := regexp.MustCompile(`(?m)^(\s*(?:const\s+)?(?:Version|version)\s*(?:string\s*)?=\s*)"[^"]+"`)
			if re.Match(data) {
				newData := re.ReplaceAll(data, []byte(fmt.Sprintf(`${1}"%s"`, ver)))
				if err := w.writeFile(p, newData, 0644); err != nil {
					return fmt.Errorf("writing %s: %w", p, err)
				}
				return nil
			}
		}
	}

	return fmt.Errorf("no Go version file found to update")
}

// Files returns the files that will be modified.
func (w *GoModuleVersionWriter) Files(pkgPath string) []string {
	paths := []string{
		filepath.Join(pkgPath, "version.go"),
		filepath.Join(pkgPath, "internal", "version", "version.go"),
		filepath.Join(pkgPath, "pkg", "version", "version.go"),
	}
	for _, p := range paths {
		if _, err := w.stat(p); err == nil {
			return []string{p}
		}
	}
	return nil
}

// -------------------------------------------------------------------
// Maven Version Writer (pom.xml)
// -------------------------------------------------------------------

// MavenVersionWriter handles versioning for Maven packages.
type MavenVersionWriter struct{ fileAccess }

// CanHandle returns true for Maven packages.
func (w *MavenVersionWriter) CanHandle(pkgType monorepo.PackageType) bool {
	return pkgType == monorepo.PackageTypeMaven
}

// ReadVersion reads the version from pom.xml.
func (w *MavenVersionWriter) ReadVersion(ctx context.Context, pkgPath string) (string, error) {
	pomPath := filepath.Join(pkgPath, "pom.xml")
	data, err := w.readFile(pomPath)
	if err != nil {
		return "", fmt.Errorf("reading pom.xml: %w", err)
	}

	// Extract version from project element (not parent or dependency)
	re := regexp.MustCompile(`(?s)<project[^>]*>.*?<version>([^<]+)</version>`)
	if matches := re.FindSubmatch(data); len(matches) >= 2 {
		return string(matches[1]), nil
	}

	return "", fmt.Errorf("version not found in pom.xml")
}

// WriteVersion updates the version in pom.xml.
func (w *MavenVersionWriter) WriteVersion(ctx context.Context, pkgPath, ver string) error {
	pomPath := filepath.Join(pkgPath, "pom.xml")
	data, err := w.readFile(pomPath)
	if err != nil {
		return fmt.Errorf("reading pom.xml: %w", err)
	}

	// Replace version in project element
	// This is simplified - a proper implementation would use XML parsing
	re := regexp.MustCompile(`(?s)(<project[^>]*>.*?<version>)[^<]+(</version>)`)
	newData := re.ReplaceAll(data, []byte(fmt.Sprintf("${1}%s${2}", ver)))

	if err := w.writeFile(pomPath, newData, 0644); err != nil {
		return fmt.Errorf("writing pom.xml: %w", err)
	}

	return nil
}

// Files returns the files that will be modified.
func (w *MavenVersionWriter) Files(pkgPath string) []string {
	return []string{filepath.Join(pkgPath, "pom.xml")}
}

// -------------------------------------------------------------------
// Gradle Version Writer (build.gradle, build.gradle.kts)
// -------------------------------------------------------------------

// GradleVersionWriter handles versioning for Gradle packages.
type GradleVersionWriter struct{ fileAccess }

// CanHandle returns true for Gradle packages.
func (w *GradleVersionWriter) CanHandle(pkgType monorepo.PackageType) bool {
	return pkgType == monorepo.PackageTypeGradle
}

// ReadVersion reads the version from build.gradle or build.gradle.kts.
func (w *GradleVersionWriter) ReadVersion(ctx context.Context, pkgPath string) (string, error) {
	// Try build.gradle.kts first (Kotlin DSL)
	ktsPath := filepath.Join(pkgPath, "build.gradle.kts")
	if data, err := w.readFile(ktsPath); err == nil {
		re := regexp.MustCompile(`(?m)^\s*version\s*=\s*"([^"]+)"`)
		if matches := re.FindSubmatch(data); len(matches) >= 2 {
			return string(matches[1]), nil
		}
	}

	// Try build.gradle (Groovy)
	groovyPath := filepath.Join(pkgPath, "build.gradle")
	if data, err := w.readFile(groovyPath); err == nil {
		re := regexp.MustCompile(`(?m)^\s*version\s*[=:]\s*['"]?([^'"]+)['"]?`)
		if matches := re.FindSubmatch(data); len(matches) >= 2 {
			return strings.TrimSpace(string(matches[1])), nil
		}
	}

	return "", fmt.Errorf("version not found in Gradle files")
}

// WriteVersion updates the version in Gradle build files.
func (w *GradleVersionWriter) WriteVersion(ctx context.Context, pkgPath, ver string) error {
	// Try build.gradle.kts first
	ktsPath := filepath.Join(pkgPath, "build.gradle.kts")
	if data, err := w.readFile(ktsPath); err == nil {
		re := regexp.MustCompile(`(?m)^(\s*version\s*=\s*)"[^"]+"`)
		if re.Match(data) {
			newData := re.ReplaceAll(data, []byte(fmt.Sprintf(`${1}"%s"`, ver)))
			if err := w.writeFile(ktsPath, newData, 0644); err != nil {
				return fmt.Errorf("writing build.gradle.kts: %w", err)
			}
			return nil
		}
	}

	// Try build.gradle
	groovyPath := filepath.Join(pkgPath, "build.gradle")
	if data, err := w.readFile(groovyPath); err == nil {
		re := regexp.MustCompile(`(?m)^(\s*version\s*[=:]\s*)['"]?[^'"]+['"]?`)
		if re.Match(data) {
			newData := re.ReplaceAll(data, []byte(fmt.Sprintf(`${1}'%s'`, ver)))
			if err := w.writeFile(groovyPath, newData, 0644); err != nil {
				return fmt.Errorf("writing build.gradle: %w", err)
			}
			return nil
		}
	}

	return fmt.Errorf("no Gradle build file found to update")
}

// Files returns the files that will be modified.
func (w *GradleVersionWriter) Files(pkgPath string) []string {
	ktsPath := filepath.Join(pkgPath, "build.gradle.kts")
	if _, err := w.stat(ktsPath); err == nil {
		return []string{ktsPath}
	}
	groovyPath := filepath.Join(pkgPath, "build.gradle")
	if _, err := w.stat(groovyPath); err == nil {
		return []string{groovyPath}
	}
	return nil
}

// -------------------------------------------------------------------
// Composer Version Writer (composer.json)
// -------------------------------------------------------------------

// ComposerVersionWriter handles versioning for PHP/Composer packages.
type ComposerVersionWriter struct{ fileAccess }

// CanHandle returns true for Composer packages.
func (w *ComposerVersionWriter) CanHandle(pkgType monorepo.PackageType) bool {
	return pkgType == monorepo.PackageTypeComposer
}

// ReadVersion reads the version from composer.json.
func (w *ComposerVersionWriter) ReadVersion(ctx context.Context, pkgPath string) (string, error) {
	composerPath := filepath.Join(pkgPath, "composer.json")
	data, err := w.readFile(composerPath)
	if err != nil {
		return "", fmt.Errorf("reading composer.json: %w", err)
	}

	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return "", fmt.Errorf("parsing composer.json: %w", err)
	}

	return pkg.Version, nil
}

// WriteVersion updates the version in composer.json.
func (w *ComposerVersionWriter) WriteVersion(ctx context.Context, pkgPath, ver string) error {
	composerPath := filepath.Join(pkgPath, "composer.json")
	data, err := w.readFile(composerPath)
	if err != nil {
		return fmt.Errorf("reading composer.json: %w", err)
	}

	var pkg map[string]interface{}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return fmt.Errorf("parsing composer.json: %w", err)
	}

	pkg["version"] = ver

	output, err := json.MarshalIndent(pkg, "", "    ")
	if err != nil {
		return fmt.Errorf("marshaling composer.json: %w", err)
	}

	output = append(output, '\n')

	if err := w.writeFile(composerPath, output, 0644); err != nil {
		return fmt.Errorf("writing composer.json: %w", err)
	}

	return nil
}

// Files returns the files that will be modified.
func (w *ComposerVersionWriter) Files(pkgPath string) []string {
	return []string{filepath.Join(pkgPath, "composer.json")}
}

// -------------------------------------------------------------------
// Gem Version Writer (*.gemspec, lib/*/version.rb)
// -------------------------------------------------------------------

// GemVersionWriter handles versioning for Ruby gems.
type GemVersionWriter struct{ fileAccess }

// CanHandle returns true for Ruby gems.
func (w *GemVersionWriter) CanHandle(pkgType monorepo.PackageType) bool {
	return pkgType == monorepo.PackageTypeGem
}

// ReadVersion reads the version from gemspec or version.rb.
func (w *GemVersionWriter) ReadVersion(ctx context.Context, pkgPath string) (string, error) {
	// Try version.rb first (preferred location)
	versionFiles, _ := filepath.Glob(filepath.Join(pkgPath, "lib", "*", "version.rb"))
	for _, vf := range versionFiles {
		if data, err := w.readFile(vf); err == nil {
			re := regexp.MustCompile(`VERSION\s*=\s*["']([^"']+)["']`)
			if matches := re.FindSubmatch(data); len(matches) >= 2 {
				return string(matches[1]), nil
			}
		}
	}

	// Try gemspec
	gemspecs, _ := filepath.Glob(filepath.Join(pkgPath, "*.gemspec"))
	for _, gs := range gemspecs {
		if data, err := w.readFile(gs); err == nil {
			re := regexp.MustCompile(`\.version\s*=\s*["']([^"']+)["']`)
			if matches := re.FindSubmatch(data); len(matches) >= 2 {
				return string(matches[1]), nil
			}
		}
	}

	return "", fmt.Errorf("version not found in gem files")
}

// WriteVersion updates the version in gem files.
func (w *GemVersionWriter) WriteVersion(ctx context.Context, pkgPath, ver string) error {
	var wrote bool

	// Update version.rb if exists
	versionFiles, _ := filepath.Glob(filepath.Join(pkgPath, "lib", "*", "version.rb"))
	for _, vf := range versionFiles {
		if data, err := w.readFile(vf); err == nil {
			re := regexp.MustCompile(`(VERSION\s*=\s*)["'][^"']+["']`)
			if re.Match(data) {
				newData := re.ReplaceAll(data, []byte(fmt.Sprintf(`${1}"%s"`, ver)))
				if err := w.writeFile(vf, newData, 0644); err != nil {
					return fmt.Errorf("writing %s: %w", vf, err)
				}
				wrote = true
			}
		}
	}

	if !wrote {
		return fmt.Errorf("no gem version file found to update")
	}

	return nil
}

// Files returns the files that will be modified.
func (w *GemVersionWriter) Files(pkgPath string) []string {
	versionFiles, _ := filepath.Glob(filepath.Join(pkgPath, "lib", "*", "version.rb"))
	return versionFiles
}

// -------------------------------------------------------------------
// NuGet Version Writer (*.csproj)
// -------------------------------------------------------------------

// NuGetVersionWriter handles versioning for .NET/NuGet packages.
type NuGetVersionWriter struct{ fileAccess }

// CanHandle returns true for NuGet packages.
func (w *NuGetVersionWriter) CanHandle(pkgType monorepo.PackageType) bool {
	return pkgType == monorepo.PackageTypeNuGet
}

// ReadVersion reads the version from .csproj file.
func (w *NuGetVersionWriter) ReadVersion(ctx context.Context, pkgPath string) (string, error) {
	csproj, _ := filepath.Glob(filepath.Join(pkgPath, "*.csproj"))
	if len(csproj) == 0 {
		return "", fmt.Errorf("no .csproj file found")
	}

	data, err := w.readFile(csproj[0])
	if err != nil {
		return "", fmt.Errorf("reading .csproj: %w", err)
	}

	re := regexp.MustCompile(`<Version>([^<]+)</Version>`)
	if matches := re.FindSubmatch(data); len(matches) >= 2 {
		return string(matches[1]), nil
	}

	return "", fmt.Errorf("version not found in .csproj")
}

// WriteVersion updates the version in .csproj file.
func (w *NuGetVersionWriter) WriteVersion(ctx context.Context, pkgPath, ver string) error {
	csproj, _ := filepath.Glob(filepath.Join(pkgPath, "*.csproj"))
	if len(csproj) == 0 {
		return fmt.Errorf("no .csproj file found")
	}

	data, err := w.readFile(csproj[0])
	if err != nil {
		return fmt.Errorf("reading .csproj: %w", err)
	}

	re := regexp.MustCompile(`(<Version>)[^<]+(</Version>)`)
	newData := re.ReplaceAll(data, []byte(fmt.Sprintf("${1}%s${2}", ver)))

	if err := w.writeFile(csproj[0], newData, 0644); err != nil {
		return fmt.Errorf("writing .csproj: %w", err)
	}

	return nil
}

// Files returns the files that will be modified.
func (w *NuGetVersionWriter) Files(pkgPath string) []string {
	csproj, _ := filepath.Glob(filepath.Join(pkgPath, "*.csproj"))
	return csproj
}

// -------------------------------------------------------------------
// Directory Version Writer (VERSION file)
// -------------------------------------------------------------------

// DirectoryVersionWriter handles versioning for plain directories using a VERSION file.
type DirectoryVersionWriter struct{ fileAccess }

// CanHandle returns true for directory type packages.
func (w *DirectoryVersionWriter) CanHandle(pkgType monorepo.PackageType) bool {
	return pkgType == monorepo.PackageTypeDirectory
}

// ReadVersion reads the version from VERSION file.
func (w *DirectoryVersionWriter) ReadVersion(ctx context.Context, pkgPath string) (string, error) {
	versionPath := filepath.Join(pkgPath, "VERSION")
	data, err := w.readFile(versionPath)
	if err != nil {
		return "", fmt.Errorf("reading VERSION file: %w", err)
	}

	return strings.TrimSpace(string(data)), nil
}

// WriteVersion updates the version in VERSION file.
func (w *DirectoryVersionWriter) WriteVersion(ctx context.Context, pkgPath, ver string) error {
	versionPath := filepath.Join(pkgPath, "VERSION")
	if err := w.writeFile(versionPath, []byte(ver+"\n"), 0644); err != nil {
		return fmt.Errorf("writing VERSION file: %w", err)
	}
	return nil
}

// Files returns the files that will be modified.
func (w *DirectoryVersionWriter) Files(pkgPath string) []string {
	return []string{filepath.Join(pkgPath, "VERSION")}
}

// -------------------------------------------------------------------
// Composite Version Writer (combines multiple writers)
// -------------------------------------------------------------------

// CompositeVersionWriter applies multiple writers based on package type.
//
// Every read and write is bound to the repository root it is given: package paths and manifest
// names come from the repository being released, and a manifest that is a symlink, or sits in a
// directory reached through one, must not lead relicta to read or rewrite a file outside it.
type CompositeVersionWriter struct {
	registry *VersionWriterRegistry
}

// NewCompositeVersionWriter creates a composite writer with all built-in writers.
func NewCompositeVersionWriter() *CompositeVersionWriter {
	return &CompositeVersionWriter{
		registry: NewVersionWriterRegistry(),
	}
}

// CanHandle returns true if any registered writer can handle the type.
func (w *CompositeVersionWriter) CanHandle(pkgType monorepo.PackageType) bool {
	_, ok := w.registry.GetWriter(pkgType)
	return ok
}

// writerIn returns the writer for pkgType with its file access confined to root.
func (w *CompositeVersionWriter) writerIn(root string, pkgType monorepo.PackageType) (monorepo.VersionFileWriter, func(), error) {
	if _, ok := w.registry.GetWriter(pkgType); !ok {
		return nil, nil, fmt.Errorf("no version writer for package type: %s", pkgType)
	}
	files, err := fileutil.OpenRootFiles(root)
	if err != nil {
		return nil, nil, fmt.Errorf("open repository root: %w", err)
	}
	writer, _ := newVersionWriterRegistry(files).GetWriter(pkgType)
	return writer, func() { _ = files.Close() }, nil
}

// ReadVersion reads the version of the package at pkgPath, inside the repository at root.
func (w *CompositeVersionWriter) ReadVersion(ctx context.Context, root, pkgPath string, pkgType monorepo.PackageType) (version.SemanticVersion, error) {
	writer, done, err := w.writerIn(root, pkgType)
	if err != nil {
		return version.Zero, err
	}
	defer done()

	verStr, err := writer.ReadVersion(ctx, pkgPath)
	if err != nil {
		return version.Zero, err
	}
	return version.Parse(verStr)
}

// WriteVersion writes ver into the package at pkgPath, inside the repository at root.
func (w *CompositeVersionWriter) WriteVersion(ctx context.Context, root, pkgPath string, pkgType monorepo.PackageType, ver version.SemanticVersion) error {
	writer, done, err := w.writerIn(root, pkgType)
	if err != nil {
		return err
	}
	defer done()

	return writer.WriteVersion(ctx, pkgPath, ver.String())
}

// Files returns the files that will be modified.
func (w *CompositeVersionWriter) Files(pkgPath string, pkgType monorepo.PackageType) []string {
	writer, ok := w.registry.GetWriter(pkgType)
	if !ok {
		return nil
	}
	return writer.Files(pkgPath)
}

// manifestFiles is how version writers reach manifests: fileutil.RootFiles bound to the
// repository root in production.
type manifestFiles interface {
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte, perm os.FileMode) error
	Stat(path string) (os.FileInfo, error)
}

// fileAccess gives a version writer its file operations. Bound (files set), every path is
// confined to the repository root. Unbound, as when a writer is built on its own, each
// operation confines itself to the directory of the file it touches, so a manifest that is a
// symlink out of its package is refused either way.
type fileAccess struct {
	files manifestFiles
}

func (a fileAccess) in(path string, op func(files manifestFiles) error) error {
	if a.files != nil {
		return op(a.files)
	}
	files, err := fileutil.OpenRootFiles(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = files.Close() }()
	return op(files)
}

func (a fileAccess) readFile(path string) (data []byte, err error) {
	err = a.in(path, func(f manifestFiles) error {
		data, err = f.ReadFile(path)
		return err
	})
	return data, err
}

func (a fileAccess) stat(path string) (info os.FileInfo, err error) {
	err = a.in(path, func(f manifestFiles) error {
		info, err = f.Stat(path)
		return err
	})
	return info, err
}

func (a fileAccess) writeFile(path string, data []byte, perm os.FileMode) error {
	return a.in(path, func(f manifestFiles) error { return f.WriteFile(path, data, perm) })
}

// writePreservingMode rewrites a manifest with the permissions it already had.
//
// A fixed 0644 would widen a manifest somebody deliberately kept private, and a release is not
// the moment to change who can read a file.
func (a fileAccess) writePreservingMode(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if info, err := a.stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return a.writeFile(path, data, mode)
}
