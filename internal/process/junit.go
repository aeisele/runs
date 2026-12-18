package process

import (
	"archive/zip"
	"context"
	_ "embed"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/aeisele/runs/internal/gradle"
	"github.com/aeisele/runs/internal/model"
	"github.com/aeisele/runs/internal/planner"
)

//go:embed RunsJUnit.java
var junitSource []byte

// Check the resolved classpath itself. Artifact names and declared Gradle
// dependencies cannot tell us whether the required API is present.
func hasLauncher(cp string) bool {
	const class = "org/junit/platform/launcher/core/LauncherFactory.class"
	for _, entry := range filepath.SplitList(cp) {
		if st, err := os.Stat(entry); err != nil {
			continue
		} else if st.IsDir() {
			if st, err := os.Stat(filepath.Join(entry, class)); err == nil && st.Mode().IsRegular() {
				return true
			}
			continue
		}
		jar, err := zip.OpenReader(entry)
		if err != nil {
			continue
		}
		_, err = jar.Open(class)
		jar.Close()
		if err == nil {
			return true
		}
	}
	return false
}

func LaunchJUnit(ctx context.Context, rt gradle.Runtime, app model.Application, test model.JUnit, stdin io.Reader, stdout, stderr io.Writer) (int, *model.Diagnostic) {
	compiler := "javac"
	if runtime.GOOS == "windows" {
		compiler += ".exe"
	}
	if !planner.Executable(filepath.Join(filepath.Dir(rt.Java), compiler)) {
		d := model.Error("E_JUNIT_JDK", "JUnit source launch requires a full JDK.", "Use --java-home with a JDK supporting source-file launch (11 or newer).")
		return 5, &d
	}
	if !hasLauncher(rt.Classpath) {
		d := model.Error("E_JUNIT_RUNTIME", "The project test runtime lacks the JUnit Platform launcher.", "Declare org.junit.platform:junit-platform-launcher and a compatible test engine in the Gradle test runtime.")
		return 5, &d
	}
	dir, err := os.MkdirTemp("", "runs-junit-")
	if err == nil {
		defer os.RemoveAll(dir)
		app.MainClass = filepath.Join(dir, "RunsJUnit.java")
		err = os.WriteFile(app.MainClass, junitSource, 0600)
	}
	if err != nil {
		d := model.Error("E_JUNIT_LAUNCHER", "Could not prepare the JUnit launcher.", "Check temporary directory permissions.")
		return 5, &d
	}
	app.ProgramArgs = model.Arguments{test.Class}
	if test.Selector == "method" {
		app.ProgramArgs = append(app.ProgramArgs, test.Method)
	}
	return Launch(ctx, rt, app, stdin, stdout, stderr)
}
