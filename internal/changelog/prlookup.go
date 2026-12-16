package changelog

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// prLocator finds the pull request that added a file, so a changefile written
// before its PR existed can still link to it.
type prLocator interface {
	// SourcePR is the URL of the pull request in repo ("owner/name") whose commit
	// added path, or "" when there's none to find.
	SourcePR(ctx context.Context, repo, path string) string
}

// the `(#123)` GitHub appends to a squash-merged commit's subject
var squashSubjectRegex = regexp.MustCompile(`\(#(\d+)\)$`)

type gitLocator struct{}

// SourcePR reads the PR number off the subject of the commit that added path. The SDKs
// squash-merge PRs, so this is all it takes; GitHub's commit-to-PR lookup isn't a fallback
// because it names any PR that carried the commit, like a later merge into another branch.
//
// Anything that isn't a squash merge (an uncommitted file, a direct push, no git at all) has
// no PR to find.
func (gitLocator) SourcePR(ctx context.Context, repo, path string) string {
	dir, name := filepath.Split(path)
	if dir == "" {
		dir = "."
	}

	// `-C` makes this work no matter which checkout the process is in.
	//
	// `--no-renames` keeps git from calling an add a rename: changefiles are short and alike,
	// so a commit that deletes one and adds another could otherwise lead to the wrong PR.
	//
	// the `--format` w/ null bytes includes information about the parent commit, so we can determine if we're failing to find because a clone is too shallow
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "log",
		"--no-renames", "--diff-filter=A", "--format=%P%x00%s", "-1", "--", name).Output()

	// failing to find is fine
	if err != nil {
		return ""
	}

	parents, subject, _ := strings.Cut(strings.TrimSpace(string(out)), "\x00")
	if parents == "" {
		return ""
	}

	m := squashSubjectRegex.FindStringSubmatch(subject)
	if m == nil {
		return ""
	}
	return fmt.Sprintf("https://github.com/%s/pull/%s", repo, m[1])
}
