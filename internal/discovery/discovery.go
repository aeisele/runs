// Package discovery finds configuration files without running repository programs.
package discovery

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/aeisele/runs/internal/model"
)

const Workspace = ".idea/workspace.xml"

var shared = []struct{ dir, suffix string }{
	{".idea/runConfigurations", ".xml"},
	{".run", ".run.xml"},
}

var gradleFiles = []string{"settings.gradle", "settings.gradle.kts", "build.gradle", "build.gradle.kts"}

func HasGradle(root string) bool {
	for _, name := range gradleFiles {
		if st, err := os.Stat(filepath.Join(root, name)); err == nil && st.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func markers(dir string, workspace bool) bool {
	if workspace {
		if _, err := os.Lstat(filepath.Join(dir, Workspace)); err == nil {
			return true
		}
	}
	for _, loc := range shared {
		if st, err := os.Lstat(filepath.Join(dir, loc.dir)); err == nil && (st.IsDir() || st.Mode()&os.ModeSymlink != 0) {
			return true
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
		return true
	}
	if st, err := os.Stat(filepath.Join(dir, "pom.xml")); err == nil && st.Mode().IsRegular() {
		return true
	}
	return HasGradle(dir)
}

// ErrNoMarker means that the search for a root worked but found no marker.
var ErrNoMarker = errors.New("no project root marker")

// Root selects the nearest ancestor with any marker, unless explicitly set.
func Root(start, override string, workspace bool) (string, error) {
	if override != "" {
		start = override
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", fs.ErrInvalid
	}
	for {
		if override != "" || markers(dir, workspace) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNoMarker
		}
		dir = parent
	}
}

const maxFile = 1 << 20

func read(root *os.Root, path string) ([]byte, error) {
	st, err := root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxFile {
		return nil, fs.ErrInvalid
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if len(data) > maxFile {
		return nil, fs.ErrInvalid
	}
	return data, err
}

// Scan visits immediate children in slash-normalized path order. os.Root
// confines directory lookup and file reads. Reject symlinked XML files even
// within the root, since they could point at private workspace settings.
func Scan(dir string, workspace bool, visit func(path string, data []byte)) []model.Diagnostic {
	ds := []model.Diagnostic{}
	problem := func(path string) {
		d := model.Error("E_CONFIG_READ", "Cannot read configuration path.", "Check permissions and use regular files with UTF-8 names up to 1 MiB inside the root. Symlinked configurations are unsupported.")
		d.Source = path
		ds = append(ds, d)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		problem(".")
		return ds
	}
	defer root.Close()
	for _, loc := range shared {
		// .idea/workspace.xml sorts between the two shared directories.
		if workspace && loc.dir == ".run" {
			if st, err := root.Lstat(".idea"); err == nil && !st.IsDir() {
				problem(Workspace)
			} else if data, err := read(root, filepath.FromSlash(Workspace)); err == nil {
				visit(Workspace, data)
			} else if !os.IsNotExist(err) {
				problem(Workspace)
			}
		}
		st, err := root.Lstat(filepath.FromSlash(loc.dir))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !st.IsDir() {
			problem(loc.dir)
			continue
		}
		entries, err := fs.ReadDir(root.FS(), loc.dir)
		if err != nil {
			if !os.IsNotExist(err) {
				problem(loc.dir)
			}
			continue
		}
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), loc.suffix) {
				continue
			}
			path := loc.dir + "/" + entry.Name()
			if !utf8.ValidString(path) {
				problem(loc.dir)
				continue
			}
			data, err := read(root, filepath.FromSlash(path))
			if err != nil {
				problem(path)
				continue
			}
			visit(path, data)
		}
	}
	return ds
}

// Numeric selectors are reserved even when they overflow or a configuration
// has a matching display name. Its full ID remains usable.
func Numeric(query string) bool {
	return query != "" && strings.Trim(query, "0123456789") == ""
}

func Lookup(specs []model.RunSpec, query string) (model.RunSpec, *model.Diagnostic) {
	if Numeric(query) {
		index, err := strconv.Atoi(query)
		if err == nil && index < len(specs) {
			return specs[index], nil
		}
		hint := "No configurations found. Check the project root with runs doctor."
		if len(specs) != 0 {
			hint = fmt.Sprintf("Choose 0 through %d from runs list. Use the full ID for a numeric name.", len(specs)-1)
		}
		d := model.Error("E_INDEX_OUT_OF_RANGE", "That number is outside the current configuration list.", hint)
		return model.RunSpec{}, &d
	}
	var found model.RunSpec
	var ids []string
	for _, s := range specs {
		if s.ID == query {
			return s, nil
		}
		if s.Name == query {
			found = s
			ids = append(ids, s.ID)
		}
	}
	if len(ids) == 1 {
		return found, nil
	}
	d := model.Error("E_CONFIG_NOT_FOUND", "No configuration matches.", "Use runs list to check numbers, exact names and IDs.")
	if len(ids) > 1 {
		d = model.Error("E_AMBIGUOUS_NAME", "More than one configuration has that name.", "Choose a number from runs list or one of the matching IDs.")
		d.Candidates = ids
	}
	return model.RunSpec{}, &d
}
