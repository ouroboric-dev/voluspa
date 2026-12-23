// SPDX-FileCopyrightText: 2026 Bruno Guilhermo de Barros Valério
// SPDX-License-Identifier: AGPL-3.0-only

package voluspa

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// oldCommandNames matches the names `ygg` answered to before the command tree of the proposal
// `ygg-commands-from-scripts` (B-538, B-539): each now answers "unknown command".
var oldCommandNames = regexp.MustCompile("ygg (approve|reject|resume|retry|review|grade|score|record|report|status|metrics|board|pin|deps|starter|workspace)\\b|ygg runs rm")

// A graph's comments, and the architecture page, tell a session or a person which command to run:
// none of it may name a command that no longer exists.
func TestNoTextNamesAnOldCommand(t *testing.T) {
	var files []string
	for _, root := range []string{"graphs", "software", "docs"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && (strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".md")) {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
	if len(files) == 0 {
		t.Fatal("no graph or doc file found")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if m := oldCommandNames.FindString(line); m != "" {
				t.Errorf("%s:%d names the old command %q", file, i+1, m)
			}
		}
	}
}
