package agent

import (
	"context"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// changedLineCounts returns changed (added + deleted) lines per file for
// target, counting untracked files' lines for a working-tree review.
func changedLineCounts(ctx context.Context, repoRoot string, target reviewTarget) map[string]int {
	counts := map[string]int{}
	raw, _ := runReviewGit(ctx, repoRoot, append([]string{"diff", "--numstat"}, target.diffBase()...)...)
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 || fields[2] == "" {
			continue
		}
		added, _ := strconv.Atoi(fields[0]) // "-" for binary files counts as 0
		deleted, _ := strconv.Atoi(fields[1])
		counts[numstatPath(fields[2])] += max(added+deleted, 1)
	}
	if target.kind == reviewTargetWorkingTree {
		for _, rel := range listUntracked(ctx, repoRoot, nil) {
			counts[rel] = countFileLines(filepath.Join(repoRoot, rel))
		}
	}
	return counts
}

// numstatPath resolves a numstat rename entry ("old => new" or
// "dir/{old => new}/f") to the new path.
func numstatPath(p string) string {
	if !strings.Contains(p, " => ") {
		return p
	}
	if open := strings.Index(p, "{"); open >= 0 {
		if end := strings.Index(p[open:], "}"); end >= 0 {
			inner := p[open+1 : open+end]
			if _, after, ok := strings.Cut(inner, " => "); ok {
				return filepath.ToSlash(filepath.Clean(p[:open] + after + p[open+end+1:]))
			}
		}
	}
	_, after, _ := strings.Cut(p, " => ")
	return after
}

func countFileLines(path string) int {
	lines, ok := readLinesCapped(path, untrackedLineCountCap)
	if !ok {
		return 1
	}
	return max(lines, 1)
}

// planReviewGroups splits files into reviewer slices. Files are ordered by
// path so a slice keeps neighbouring files (same package/directory) together.
func planReviewGroups(counts map[string]int, linesPerReviewer int) [][]string {
	if len(counts) == 0 {
		return nil
	}
	files := make([]string, 0, len(counts))
	total := 0
	for f, n := range counts {
		files = append(files, f)
		total += n
	}
	sort.Strings(files)
	if total <= linesPerReviewer*5/4 || len(files) == 1 {
		return [][]string{files}
	}

	n := min(min((total+linesPerReviewer-1)/linesPerReviewer, reviewMaxReviewers), len(files))
	groups := make([][]string, 0, n)
	var current []string
	acc := 0
	for i, f := range files {
		current = append(current, f)
		acc += counts[f]
		remainingFiles := len(files) - i - 1
		remainingGroups := n - len(groups) - 1
		if remainingGroups > 0 && remainingFiles >= remainingGroups && acc >= total*(len(groups)+1)/n {
			groups = append(groups, current)
			current = nil
		}
	}
	if len(current) > 0 {
		groups = append(groups, current)
	}
	return groups
}
