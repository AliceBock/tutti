package agent

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// TestEvidenceProject groups linked checkouts by their common Git directory.
// For an ordinary session, only that exact canonical folder is eligible.
func TestEvidenceProject(ctx context.Context, cwd string) (project, head string, err error) {
	if !filepath.IsAbs(cwd) || strings.HasPrefix(filepath.ToSlash(cwd), "//") {
		return "", "", ErrInvalidArgument
	}
	dir, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return "", "", ErrInvalidArgument
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", "", ErrInvalidArgument
	}

	ctx, cancel := context.WithTimeout(ctx, gitBranchListTimeout)
	defer cancel()
	output, err := runGit(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir", "--verify", "HEAD")
	if err != nil {
		var exit *exec.ExitError
		if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() != 128 || !plainEvidenceDirectory(dir) {
			return "", "", ErrInvalidArgument
		}
		return fmt.Sprintf("%x", sha256.Sum256([]byte("directory:"+dir))), "", nil
	}
	common, head, ok := strings.Cut(strings.TrimSuffix(output, "\n"), "\n")
	if !ok || !filepath.IsAbs(common) || !handoffCommitSHA.MatchString(head) {
		return "", "", ErrInvalidArgument
	}
	common, err = filepath.EvalSymlinks(common)
	if err != nil {
		return "", "", ErrInvalidArgument
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte("repository:"+common))), head, nil
}

// A Git failure in an inaccessible or unborn repository cannot fall back
// to the directory namespace. Probe only for markers, never their contents.
func plainEvidenceDirectory(dir string) bool {
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); !errors.Is(err, os.ErrNotExist) {
			return false
		}
		parent := filepath.Dir(dir)
		if dir == parent {
			return true
		}
		dir = parent
	}
}
