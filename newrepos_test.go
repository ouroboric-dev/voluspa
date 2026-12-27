// SPDX-FileCopyrightText: 2026 Bruno Guilhermo de Barros Valério
// SPDX-License-Identifier: AGPL-3.0-only

package voluspa

import (
	"os"
	"slices"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// TestAChangeCreatesNoRepository: Odin creates a repository only at an init node, and the graphs of a change have none.
// Each graph they include is looked at too, since the flat graph holds its nodes.
func TestAChangeCreatesNoRepository(t *testing.T) {
	inits := func(name string) int {
		n := 0
		for _, node := range mustResolve(t, name, nil, nil).Flat.All() {
			if node.Kind == schema.KindInit {
				n++
			}
		}
		return n
	}
	for _, name := range []string{"change", "change-small"} {
		if n := inits(name); n != 0 {
			t.Errorf("%s has %d init nodes, want none", name, n)
		}
	}
	if n := inits("software"); n != 1 { // the test sees them
		t.Errorf("software has %d init nodes, want 1", n)
	}
}

// TestOnlyTheGraphsOfNewSoftwareCreateRepositories: an init node creates repositories only with creates: true. The graphs
// that build new software have it, and redesign, which changes software that is there, does not.
func TestOnlyTheGraphsOfNewSoftwareCreateRepositories(t *testing.T) {
	want := map[string]bool{"software": true, "software-checks-once": true, "software-scenarios": true, "software-web": true,
		"redesign": false, "change": false, "change-small": false, "ui-design": false}
	entries, err := os.ReadDir("graphs")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		creates, listed := want[e.Name()]
		if !listed {
			t.Errorf("graphs/%s: say here whether it builds new software", e.Name())
		}
		got := false
		walk(parseGraphPart(t, e.Name()).Nodes, func(n schema.PartNode) { got = got || n.Creates })
		if got != creates {
			t.Errorf("graphs/%s creates repositories: %v, want %v", e.Name(), got, creates)
		}
	}
	old, err := schema.LoadGraph("software/graph.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(old.Nodes, func(n schema.Node) bool { return n.Kind == schema.KindInit && n.Creates }) {
		t.Error("software/graph.yaml creates no repository")
	}
}

// TestOnlyChangeAsksForParts: a plan can have several repositories, each merged on its own, only where a node of kind tasks has
// parts: true. The graph change has it, once. No other graph does.
func TestOnlyChangeAsksForParts(t *testing.T) {
	entries, err := os.ReadDir("graphs")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, e := range entries {
		var with []string
		walk(parseGraphPart(t, e.Name()).Nodes, func(n schema.PartNode) {
			if n.Kind == schema.KindTasks {
				seen++
			}
			if n.Parts {
				with = append(with, n.ID)
			}
		})
		var want []string
		if e.Name() == "change" {
			want = []string{"ready"}
		}
		if !slices.Equal(with, want) {
			t.Errorf("graphs/%s has parts: true at %q, want %q", e.Name(), with, want)
		}
	}
	if seen < 2 { // the test sees the graphs that could have it
		t.Errorf("%d nodes of kind tasks seen", seen)
	}
	flat := mustResolve(t, "change", nil, nil).Flat
	if !flatNode(t, flat, "ready").Parts {
		t.Error("the flat graph of change lost parts: true")
	}
}
