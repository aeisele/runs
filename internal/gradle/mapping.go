package gradle

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/aeisele/runs/internal/model"
)

type project struct {
	Path       string   `json:"path"`
	Name       string   `json:"name"`
	Directory  string   `json:"directory"`
	SourceSets []string `json:"sourceSets"`
}

// Generate candidate names from the graph. Never split the IntelliJ name:
// a dot or even the suffix ".main" can be part of a Gradle project name.
func selectProject(projects []project, module, override, sourceSet string) (string, *model.Diagnostic) {
	var root string
	seen := map[string]bool{}
	for _, p := range projects {
		if !strings.HasPrefix(p.Path, ":") || seen[p.Path] || p.Name == "" || !filepath.IsAbs(p.Directory) {
			return "", probeFailure()
		}
		if p.Path == ":" {
			root = p.Name
		}
		seen[p.Path] = true
	}
	if root == "" {
		return "", probeFailure()
	}
	var matches, available []string
	otherSet := false
	for _, p := range projects {
		if !slices.Contains(p.SourceSets, sourceSet) {
			continue
		}
		available = append(available, p.Path)
		if override != "" {
			if override == p.Path {
				return p.Path, nil
			}
			continue
		}
		qualified := root
		if p.Path != ":" {
			qualified += strings.ReplaceAll(p.Path, ":", ".")
		}
		// A project called "root.test" can collide with root's test source
		// set. Treat this as ambiguous even if only one desired set matches.
		for _, set := range p.SourceSets {
			if set != sourceSet && (module == p.Name+"."+set || module == qualified+"."+set) {
				otherSet = true
			}
		}
		if module == "" || module == p.Name || module == p.Name+"."+sourceSet || module == qualified || module == qualified+"."+sourceSet {
			matches = append(matches, p.Path)
		}
	}
	if len(matches) == 1 && !otherSet {
		return matches[0], nil
	}
	d := model.Error("E_MODULE_NOT_FOUND", "No matching Gradle "+sourceSet+" source set.", "Check the configured module or select a Gradle project with --module.")
	d.Candidates = available
	if otherSet && len(matches) == 0 {
		d = model.Error("E_UNSUPPORTED_SOURCE_SET", "The configured module selects a different source set from "+sourceSet+".", "Select a "+sourceSet+" source set or use --module to select a Gradle project.")
		d.Candidates = available
	} else if len(matches) > 1 || otherSet {
		d = model.Error("E_MODULE_AMBIGUOUS", "Several Gradle project or source set names match.", "Use --module with one of the Gradle project paths.")
		d.Candidates = matches
	}
	slices.Sort(d.Candidates)
	return "", &d
}
