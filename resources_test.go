package voluspa

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// TestEveryAgentSessionReadsTheResourceFiles: every agent session can read the files the operator gives a run (input
// resources). It holds for each library graph as it resolves with Jormungandr, and for the legacy pack's graph, which
// declares its own sessions.
func TestEveryAgentSessionReadsTheResourceFiles(t *testing.T) {
	entries, err := os.ReadDir("graphs")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := schema.LoadGraph(filepath.Join("software", "graph.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	graphs := map[string]*schema.Graph{"software/graph.yaml": legacy}
	for _, e := range entries {
		// A graph part (it declares inputs) does not run by itself: its sessions are checked in the graphs that
		// include it.
		if len(parseGraphPart(t, e.Name()).Inputs) > 0 {
			continue
		}
		graphs["voluspa/"+e.Name()] = mustResolve(t, e.Name(), nil, nil).Flat
	}
	for name, g := range graphs {
		sessions := 0
		check := func(who string, input []string) {
			sessions++
			if !slices.Contains(input, schema.SourceResources) {
				t.Errorf("%s: %s does not read %s: its input is %v", name, who, schema.SourceResources, input)
			}
		}
		for _, n := range g.All() {
			if n.Kind == schema.KindAgent || n.Kind == schema.KindLoop {
				check(n.ID, n.Input)
			}
			for _, r := range n.Reviewers {
				check(n.ID+" reviewer "+r.ID, r.Input)
			}
		}
		if sessions == 0 {
			t.Errorf("%s: no agent session found", name)
		}
	}
}
