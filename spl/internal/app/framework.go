// Package app is what the command line and the terminal interface of spl call.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
)

const frameworkVariable = "SPL_FRAMEWORK_DIR"

// FrameworkDir is the directory of the framework that spl uses: SPL_FRAMEWORK_DIR if it is set,
// and otherwise the clone that spl was built from. A wrong value is an error, because another
// framework than the one that was asked for could give other results.
func FrameworkDir() (string, error) {
	if directory := os.Getenv(frameworkVariable); directory != "" {
		directory, err := filepath.Abs(directory)
		if err != nil {
			return "", fmt.Errorf("%s: %w", frameworkVariable, err)
		}
		if !hasLoop(directory) {
			return "", fmt.Errorf("%s is %s, which has no scripts/ralph.sh", frameworkVariable, directory)
		}
		return directory, nil
	}
	// The path of this file when spl was built. With -trimpath it is not a path on the disk.
	_, file, _, _ := runtime.Caller(0)
	clone := filepath.Join(filepath.Dir(file), "..", "..", "..")
	if !filepath.IsAbs(file) || !hasLoop(clone) {
		return "", fmt.Errorf("the clone that spl was built from is gone: set %s to the directory "+
			"of the framework", frameworkVariable)
	}
	return clone, nil
}

func hasLoop(directory string) bool {
	info, err := os.Stat(filepath.Join(directory, "scripts", "ralph.sh"))
	return err == nil && info.Mode().IsRegular()
}

// Version is the release that spl was installed from or, if it was built in a clone, the commit.
func Version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "devel"
	}
	if version := info.Main.Version; version != "" && version != "(devel)" {
		return version
	}
	version, changes := "devel", ""
	for _, setting := range info.Settings {
		switch {
		case setting.Key == "vcs.revision" && len(setting.Value) >= 12:
			version += "-" + setting.Value[:12]
		case setting.Key == "vcs.modified" && setting.Value == "true":
			changes = "+dirty"
		}
	}
	return version + changes
}
