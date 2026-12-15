// Command corpus measures static compatibility of pinned, public XML blobs.
// Run from the checkout with "go run ./tools/corpus". It never downloads
// build files, clones a project, runs a wrapper, or invokes the run command.
package main

import (
	"bytes"
	"context"
	"crypto/sha1" // Git object identity, not authentication.
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"runs/internal/discovery"
	"runs/internal/intellij"
	"runs/internal/model"
)

func main() {
	if err := evaluate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var repoName = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)
var hash = regexp.MustCompile(`^[a-f0-9]{40}$`)

func evaluate() error {
	f, err := os.Open("validation/sources.tsv")
	if err != nil {
		return err
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.Comma = '\t'
	reader.FieldsPerRecord = 4
	rows, err := reader.ReadAll()
	if err != nil {
		return err
	}
	if len(rows) < 2 {
		return fmt.Errorf("expected a header and at least one pinned source")
	}
	gh, err := exec.LookPath("gh")
	if err != nil {
		return err
	}
	var results bytes.Buffer
	fmt.Fprintln(&results, "repository\ttype\tstatus\texecution settings\tblocking diagnostics")
	counts := map[string]int{}
	for _, r := range rows[1:] {
		repo, path, sha := r[0], r[1], r[2]
		if !repoName.MatchString(repo) || !hash.MatchString(sha) || !filepath.IsLocal(path) || !strings.HasSuffix(path, ".xml") {
			return fmt.Errorf("invalid corpus source for %s", repo)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		data, err := exec.CommandContext(ctx, gh, "api", "repos/"+repo+"/git/blobs/"+sha, "-H", "Accept: application/vnd.github.raw+json").Output()
		cancel()
		if err != nil {
			return fmt.Errorf("%s: check gh authentication, API limits and pinned blob availability: %w", repo, err)
		}
		checksum := sha1.New()
		fmt.Fprintf(checksum, "blob %d\x00", len(data))
		checksum.Write(data)
		if fmt.Sprintf("%x", checksum.Sum(nil)) != sha {
			return fmt.Errorf("%s: unexpected Git blob", repo)
		}
		specs, ds, err := inspect(path, data)
		if err != nil {
			return err
		}
		if len(specs) == 0 {
			counts["undiscovered"]++
			fmt.Fprintf(&results, "%s\t-\tundiscovered\t-\t%s\n", repo, reasons(ds))
		}
		for _, s := range specs {
			counts[s.Status]++
			fmt.Fprintf(&results, "%s\t%s\t%s\t%s\t%s\n", repo, s.Type, s.Status, settings(s), reasons(s.Diagnostics))
		}
	}
	fmt.Fprintf(os.Stderr, "%d files, status counts %v\n", len(rows)-1, counts)
	_, err = os.Stdout.Write(results.Bytes())
	return err
}

// Describe the recognized settings without copying arguments, paths,
// property names, profile names or environment values from public XML.
func settings(s model.RunSpec) string {
	var labels []string
	add := func(condition bool, label string) {
		if condition {
			labels = append(labels, label)
		}
	}
	if app := s.Application; app != nil {
		add(app.MainClass != "", "JVM main")
		add(app.Module != "", "module")
		add(app.Build, "make")
		add(len(app.VMArgs) > 0, "VM options")
		add(len(app.ProgramArgs) > 0, "program arguments")
		add(len(app.Env) > 0, "environment")
		if boot := app.SpringBoot; boot != nil {
			add(boot.JMX, "JMX")
			add(boot.Optimize, "optimization")
			add(boot.IncludeProvided, "provided scope")
			for _, src := range boot.Generated {
				add(src.Field == "ACTIVE_PROFILES", "active profiles")
				if src.Field == "additionalParameters" {
					labels = append(labels, "property overrides")
					break
				}
			}
		}
	}
	if b := s.Build; b != nil {
		add(len(b.Tasks) > 0, "task list")
		add(len(b.Goals) > 0, "goal list")
		add(len(b.Options) > 0, "options")
		add(len(b.Profiles) > 0, "profiles")
		add(len(b.Env) > 0, "environment")
	}
	if len(labels) == 0 {
		return "-"
	}
	return strings.Join(labels, ", ")
}

func inspect(source string, data []byte) ([]model.RunSpec, []model.Diagnostic, error) {
	root, err := os.MkdirTemp("", "runs-corpus")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(root)
	path := filepath.Join(root, filepath.FromSlash(source))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return nil, nil, err
	}
	var specs []model.RunSpec
	var problems []model.Diagnostic
	ds := discovery.Scan(root, func(path string, data []byte) {
		items, d := intellij.Decode(root, root, path, data)
		if d != nil {
			problems = append(problems, *d)
			return
		}
		specs = append(specs, items...)
	})
	return specs, append(ds, problems...), nil
}

func reasons(ds []model.Diagnostic) string {
	if len(ds) == 0 {
		return "-"
	}
	items := []string{}
	for _, d := range ds {
		reason := d.Code
		if d.Field != "" {
			reason += "(" + d.Field + ")"
		}
		items = append(items, reason)
	}
	return strings.Join(items, ", ")
}
