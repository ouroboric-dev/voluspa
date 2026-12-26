package voluspa

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ouroboric-dev/gungnir/schema"
)

// The redesign graph (change 2026-12-23-redesign-graph, backlog B-551): it rebuilds the screens of an existing
// product. It is software with a first half of its own, which reads the project: a proposal, a full spec of the
// product as it will be, its conformance against the proposal, and a plan that changes the existing code.
const redesign = "redesign"

// TestTheRedesignGraphResolves: the stages are in the order the proposal gives, the new ones use the steps of
// Jormungandr, and the graph serves the three build realms and needs a design input, as software does.
func TestTheRedesignGraphResolves(t *testing.T) {
	g := parseGraphPart(t, redesign)
	if g.Name != redesign || g.Version != "0.1.0" || g.Schema != 3 || !g.DesignInput ||
		!slices.Equal(g.Serves, []string{"midgard-react", "helheim-go", "nidavellir-go"}) {
		t.Errorf("graph = %s %s schema %d serves %v design_input %v", g.Name, g.Version, g.Schema, g.Serves, g.DesignInput)
	}

	var ids []string
	byID := map[string]schema.PartNode{}
	for _, n := range g.Nodes {
		if _, ref, ok := n.Use(); ok && n.ID == "" {
			ids = append(ids, ref.String())
			continue
		}
		ids = append(ids, n.ID)
		byID[n.ID] = n
	}
	want := []string{"proposal", "proposal-gate", "proposal-docs", "spec", "conformance", "spec-gate", "spec-docs",
		"voluspa/ui-design", "plan", "reuse-review", "plan-docs", "reuse-docs", "ready", "leaves", "plan-gate", "tasks",
		"grade", "retro"}
	if !slices.Equal(ids, want) {
		t.Fatalf("node ids = %v, want %v", ids, want)
	}
	for id, step := range map[string]string{"proposal": "jormungandr/proposal", "spec": "jormungandr/redesign-spec",
		"conformance": "jormungandr/redesign-conformance", "plan": "jormungandr/redesign-plan"} {
		if byID[id].Step != step {
			t.Errorf("node %s step = %q, want %q", id, byID[id].Step, step)
		}
	}
	if c := byID["conformance"]; c.Reviews != "spec" || len(c.Bind) != 0 {
		t.Errorf("conformance reviews %q binds %v, want reviews spec and no bind", c.Reviews, c.Bind)
	}
	if n := byID["proposal-gate"]; n.Kind != schema.KindGate || n.Gate != "design" {
		t.Errorf("proposal-gate = %+v, want gate design", n.Node)
	}
	if n := byID["spec-gate"]; n.Gate != "spec" || n.Reruns != "spec" || n.DeviationFrom != "conformance" {
		t.Errorf("spec-gate = gate %q reruns %q deviation_from %q", n.Gate, n.Reruns, n.DeviationFrom)
	}
	// The proposal is published only in the change layout; the spec is published as software publishes it, because
	// the tasks check and init read the leaves file it writes.
	if n := byID["proposal-docs"]; n.From != "proposal" || n.To != "docs" || n.Layout != schema.LayoutChange {
		t.Errorf("proposal-docs = from %q to %q layout %q, want proposal, docs, change", n.From, n.To, n.Layout)
	}
	if n := byID["spec-docs"]; n.From != "spec" || n.To != "docs" || n.Layout != "" {
		t.Errorf("spec-docs = from %q to %q layout %q, want spec, docs and no layout", n.From, n.To, n.Layout)
	}

	res := mustResolve(t, redesign, nil, nil)
	for id, w := range map[string]struct {
		turns   int
		timeout string
	}{"proposal": {40, "30m"}, "spec": {80, "60m"}, "conformance": {30, "30m"}, "plan": {60, "45m"}} {
		d, err := time.ParseDuration(w.timeout)
		if err != nil {
			t.Fatal(err)
		}
		if n := flatNode(t, res.Flat, id); n.MaxTurns != w.turns || time.Duration(n.Timeout) != d {
			t.Errorf("%s = %d turns, %v, want %d, %s", id, n.MaxTurns, time.Duration(n.Timeout), w.turns, w.timeout)
		}
	}
}

// TestRedesignKeepsSoftwaresStagesAfterTheSpec: from the UI design to the retrospective every node is software's, but
// for the plan, which is another step's, and the init node, which creates no repository here.
func TestRedesignKeepsSoftwaresStagesAfterTheSpec(t *testing.T) {
	res, soft := mustResolve(t, redesign, nil, nil), mustResolve(t, "software", nil, nil)
	after := func(nodes []schema.Node) []schema.Node {
		i := slices.IndexFunc(nodes, func(n schema.Node) bool { return n.ID == "spec-docs" })
		return nodes[i+1:]
	}
	got, want := after(res.Flat.Nodes), after(soft.Flat.Nodes)
	if !slices.Equal(flatIDs(got), flatIDs(want)) {
		t.Fatalf("nodes after spec-docs = %v, want %v", flatIDs(got), flatIDs(want))
	}
	for i := range got {
		if got[i].Kind == schema.KindInit {
			if got[i].Creates || !want[i].Creates {
				t.Errorf("node %s creates repositories: %v in redesign and %v in software, want false and true", got[i].ID, got[i].Creates, want[i].Creates)
			}
			got[i].Creates = want[i].Creates
		}
		if got[i].ID != "plan" && !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("node %s is not software's: %+v, want %+v", got[i].ID, got[i], want[i])
		}
	}
}

// TestRedesignsParametersSetItsOwnNodes: a parameter of the first half reaches the node it names.
func TestRedesignsParametersSetItsOwnNodes(t *testing.T) {
	res := mustResolve(t, redesign, map[string]string{"proposal-turns": "41", "spec-turns": "81",
		"conformance-turns": "31", "plan-turns": "61"}, nil)
	for id, turns := range map[string]int{"proposal": 41, "spec": 81, "conformance": 31, "plan": 61} {
		if n := flatNode(t, res.Flat, id); n.MaxTurns != turns {
			t.Errorf("%s = %d turns, want %d", id, n.MaxTurns, turns)
		}
	}
	for name := range parseGraphPart(t, redesign).Params {
		if strings.HasPrefix(name, "design-") {
			t.Errorf("the graph has the parameter %s, and no design node", name)
		}
	}
}
