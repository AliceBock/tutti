package agent

import (
	"context"
	"fmt"
	"strings"
)

// The preview owns this snapshot. Read the exact object named by Git status
// even if the checkout moves before diff-tree runs.
func handoffFileChanges(ctx context.Context, cwd, sha string, entries []string) string {
	committed, err := runGit(ctx, cwd, "diff-tree", "--root", "--diff-merges=first-parent",
		"--no-commit-id", "--no-renames", "--no-ext-diff", "--no-textconv", "-r", "--name-status", "-z", sha, "--")
	if err != nil {
		return ""
	}
	return handoffChangeSummary(sha, committed, entries)
}

func handoffChangeSummary(sha, committed string, status []string) string {
	const limit = 8
	var pending, saved []string
	omitted := 0
	add := func(group *[]string, code, path, version string) {
		if len(pending)+len(saved) >= limit || len(path) > 240 {
			omitted++
			return
		}
		*group = append(*group, fmt.Sprintf("%s %q%s", code, path, version))
	}
	// With rename detection disabled porcelain v2 emits ordinary and unmerged
	// tracked paths. Only the index has an object ID for staged changes.
	for _, entry := range status {
		if strings.HasPrefix(entry, "u ") {
			fields := strings.SplitN(entry, " ", 11)
			if len(fields) == 11 {
				add(&pending, fields[1], fields[10], "")
			}
		}
		if !strings.HasPrefix(entry, "1 ") {
			continue
		}
		fields := strings.SplitN(entry, " ", 9)
		if len(fields) != 9 {
			continue
		}
		version := ""
		if fields[6] != fields[7] && handoffCommitSHA.MatchString(fields[7]) && strings.Trim(fields[7], "0") != "" {
			version = " index=" + fields[7][:12]
		}
		add(&pending, fields[1], fields[8], version)
	}
	for committed != "" {
		code, rest, ok := strings.Cut(committed, "\x00")
		if !ok {
			break
		}
		path, next, ok := strings.Cut(rest, "\x00")
		if !ok {
			break
		}
		add(&saved, code, path, "")
		committed = next
	}
	if len(saved)+len(pending)+omitted == 0 {
		return ""
	}
	var summary strings.Builder
	fmt.Fprintf(&summary, "Tracked file changes (base %s)", sha)
	if len(pending) > 0 {
		summary.WriteString("\nUncommitted (index/worktree):\n" + strings.Join(pending, "\n"))
	}
	if len(saved) > 0 {
		summary.WriteString("\nCommitted (vs first parent or empty tree):\n" + strings.Join(saved, "\n"))
	}
	if omitted > 0 {
		fmt.Fprintf(&summary, "\n%d more changes omitted", omitted)
	}
	return summary.String()
}
