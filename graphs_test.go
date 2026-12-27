// SPDX-FileCopyrightText: 2026 Bruno Guilhermo de Barros Valério
// SPDX-License-Identifier: AGPL-3.0-only

package voluspa

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

func parseGraphPart(t *testing.T, name string) *schema.GraphPart {
	t.Helper()
	file := "graphs/" + name + "/graph.yaml"
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read %s: %v", file, err)
	}
	g, err := schema.ParseGraphPart(file, data)
	if err != nil {
		t.Fatalf("ParseGraphPart(%s) = %v", file, err)
	}
	return g
}

// walk visits every node of the part, the bodies of foreach and fanout nodes included.
func walk(nodes []schema.PartNode, visit func(schema.PartNode)) {
	for _, n := range nodes {
		visit(n)
		walk(n.Body, visit)
	}
}

// scopes visits every node of the part with its siblings, in order: a use stands for the node it expands to.
func scopes(nodes []schema.PartNode, visit func(nodes []schema.PartNode, i int)) {
	for i, n := range nodes {
		visit(nodes, i)
		scopes(n.Body, visit)
	}
}

// impliedReruns is the nearest agent or loop (a step or loop use, or an inline one) before the gate nodes[i] in its
// scope. An include is not a candidate: it has no id here, and the resolver looks inside it.
func impliedReruns(nodes []schema.PartNode, i int) string {
	for j := i - 1; j >= 0; j-- {
		lv, _, use := nodes[j].Use()
		if use && lv == schema.LevelGraph {
			continue
		}
		if use || nodes[j].Kind == schema.KindAgent || nodes[j].Kind == schema.KindLoop {
			return nodes[j].ID
		}
	}
	return ""
}

func TestImpliedRerunsSkipsAnInclude(t *testing.T) {
	g, err := schema.ParseGraphPart("probe.yaml", []byte(`name: probe
version: 0.1.0
schema: 3
serves: [midgard-react]
nodes:
  - id: plan
    step: jormungandr/plan
  - graph: voluspa/ui-design
  - id: plan-gate
    kind: gate
    gate: plan
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := impliedReruns(g.Nodes, 2); got != "plan" {
		t.Errorf("impliedReruns = %q, want plan", got)
	}
}

func TestTheLibraryGraphsParse(t *testing.T) {
	data, err := os.ReadFile("library.yaml")
	if err != nil {
		t.Fatal(err)
	}
	lib, err := schema.ParseLibrary("library.yaml", data)
	if err != nil {
		t.Fatalf("ParseLibrary = %v", err)
	}
	if lib.Name != "voluspa" || !slices.Equal(lib.Levels, []schema.Level{schema.LevelGraph}) {
		t.Errorf("library = %+v, want name voluspa and levels [graphs]", lib)
	}
	for _, name := range []string{"software", "ui-design", checksOnce, softwareScenarios, redesign, softwareWeb} {
		g := parseGraphPart(t, name)
		walk(g.Nodes, func(n schema.PartNode) {
			_, ref, ok := n.Use()
			if ok && ref.Library != "jormungandr" && ref.Library != "voluspa" {
				t.Errorf("%s: node %q uses %s, whose library is neither jormungandr nor voluspa", name, n.ID, ref)
			}
		})
	}
}

func TestSoftwareKeepsEveryGateInline(t *testing.T) {
	old, err := schema.LoadGraph("software/graph.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]schema.Node{}
	var collect func([]schema.Node)
	collect = func(nodes []schema.Node) {
		for _, n := range nodes {
			switch n.Kind {
			case schema.KindGate, schema.KindPublish, schema.KindTasks, schema.KindInit, schema.KindMerge,
				schema.KindPointer, schema.KindGrade, schema.KindForeach:
				c := n
				c.Body = nil
				// LoadGraph fills the default of returns when back_to is set; a part, as written, leaves it 0.
				if c.Returns == schema.DefaultReturns {
					c.Returns = 0
				}
				want[n.ID] = c
			}
			collect(n.Body)
		}
	}
	collect(old.Nodes)

	got := map[string]schema.Node{}
	for _, name := range []string{"software", "ui-design"} {
		scopes(parseGraphPart(t, name).Nodes, func(nodes []schema.PartNode, i int) {
			n := nodes[i]
			if _, _, use := n.Use(); use {
				return
			}
			if _, ok := want[n.ID]; ok {
				c := n.Node
				c.Body = nil
				// LoadGraph gives a gate with no reruns the nearest agent or loop before it in its scope; a part
				// leaves it for the resolver. The part's gate must have that same node before it.
				if n.Kind == schema.KindGate && n.Reruns == "" {
					c.Reruns = impliedReruns(nodes, i)
				}
				got[n.ID] = c
			}
		})
	}
	for id, w := range want {
		g, ok := got[id]
		if !ok {
			t.Errorf("node %q (%s) of software/graph.yaml is not inline in graphs/", id, w.Kind)
			continue
		}
		if !reflect.DeepEqual(w, g) {
			t.Errorf("node %q differs:\n legacy %+v\n part   %+v", id, w, g)
		}
	}
	// The gates, publishes and the rest stay in the same order as in the flat graph, within the software part.
	var order []string
	walk(parseGraphPart(t, "software").Nodes, func(n schema.PartNode) {
		if _, ok := want[n.ID]; ok {
			order = append(order, n.ID)
		}
	})
	var legacy []string
	var flat func([]schema.Node)
	flat = func(nodes []schema.Node) {
		for _, n := range nodes {
			if _, ok := got[n.ID]; ok && slices.Contains(order, n.ID) {
				legacy = append(legacy, n.ID)
			}
			flat(n.Body)
		}
	}
	flat(old.Nodes)
	if !slices.Equal(order, legacy) {
		t.Errorf("inline node order = %v, want %v", order, legacy)
	}
}

// TestTheChangeGraphResolves: the graph change, which plans and builds a change to an existing project (change graph
// spec §3.1), parses against Gungnir and has the nodes, binds, layouts and parameters the spec lists. It resolves with
// Jormungandr in TestTheExistingGraphsDoNotChange; Odin's smoke runs it.
func TestTheChangeGraphResolves(t *testing.T) {
	g := parseGraphPart(t, "change")
	if g.Name != "change" || g.Version != "0.1.0" || g.Schema != 3 ||
		!slices.Equal(g.Serves, []string{"midgard-react", "helheim-go", "nidavellir-go"}) || g.DesignInput {
		t.Errorf("graph = %s %s schema %d serves %v design_input %v, want change 0.1.0 schema 3, the three build realms and no design_input",
			g.Name, g.Version, g.Schema, g.Serves, g.DesignInput)
	}

	var ids []string
	byID := map[string]schema.PartNode{}
	var tasks []string
	for _, n := range g.Nodes {
		ids = append(ids, n.ID)
		byID[n.ID] = n
	}
	wantIDs := []string{"proposal", "proposal-gate", "proposal-docs", "spec", "conformance", "spec-gate", "spec-docs",
		"plan", "reuse-review", "plan-docs", "ready", "plan-gate", "tasks", "grade", "retro"}
	if !slices.Equal(ids, wantIDs) {
		t.Fatalf("node ids = %v, want %v", ids, wantIDs)
	}
	for _, n := range byID["tasks"].Body {
		tasks = append(tasks, n.ID)
		byID["tasks/"+n.ID] = n
	}
	wantTasks := []string{"implement", "feature-gate", "merge-gate", "land", "pointer-gate", "move"}
	if !slices.Equal(tasks, wantTasks) {
		t.Fatalf("tasks body = %v, want %v", tasks, wantTasks)
	}

	for id, step := range map[string]string{"proposal": "jormungandr/proposal", "spec": "jormungandr/change-spec",
		"conformance": "jormungandr/conformance", "plan": "jormungandr/change-plan",
		"reuse-review": "jormungandr/reuse-review", "retro": "jormungandr/retro"} {
		if byID[id].Step != step {
			t.Errorf("node %s step = %q, want %q", id, byID[id].Step, step)
		}
	}
	if c := byID["conformance"]; c.Reviews != "spec" || !reflect.DeepEqual(c.Bind, map[string]string{"design": "proposal"}) {
		t.Errorf("conformance reviews %q binds %v, want reviews spec and bind design: proposal", c.Reviews, c.Bind)
	}
	if r := byID["reuse-review"]; r.Reviews != "plan" || len(r.Bind) != 0 {
		t.Errorf("reuse-review reviews %q binds %v, want reviews plan and no bind", r.Reviews, r.Bind)
	}
	if g := byID["proposal-gate"]; g.Kind != schema.KindGate || g.Gate != "design" || g.Reruns != "" {
		t.Errorf("proposal-gate = %+v, want gate design", g.Node)
	}
	if g := byID["spec-gate"]; g.Gate != "spec" || g.Reruns != "spec" || g.DeviationFrom != "conformance" {
		t.Errorf("spec-gate = gate %q reruns %q deviation_from %q", g.Gate, g.Reruns, g.DeviationFrom)
	}
	if g := byID["plan-gate"]; g.Gate != "plan" || g.Reruns != "plan" {
		t.Errorf("plan-gate = gate %q reruns %q", g.Gate, g.Reruns)
	}
	for id, from := range map[string]string{"proposal-docs": "proposal", "spec-docs": "spec", "plan-docs": "plan"} {
		if n := byID[id]; n.Kind != schema.KindPublish || n.From != from || n.To != "docs" || n.Layout != schema.LayoutChange {
			t.Errorf("%s = publish from %q to %q layout %q, want from %s to docs layout change", id, n.From, n.To, n.Layout, from)
		}
	}
	if r := byID["ready"]; r.Kind != schema.KindTasks || r.From != "plan" || r.BackTo != "plan" || r.Leaves != "" {
		t.Errorf("ready = from %q back_to %q leaves %q, want from plan back_to plan and no leaves", r.From, r.BackTo, r.Leaves)
	}
	if im := byID["tasks/implement"]; im.Loop != "jormungandr/implement" || !reflect.DeepEqual(im.Unbind, []string{"ui-design"}) || len(im.Bind) != 0 {
		t.Errorf("implement = loop %q unbind %v bind %v, want loop jormungandr/implement unbinding [ui-design]", im.Loop, im.Unbind, im.Bind)
	}
	for _, id := range []string{"land", "move"} {
		n := byID["tasks/"+id]
		if n.Recheck != schema.RecheckChanged || n.BackTo != "implement" {
			t.Errorf("%s = recheck %q back_to %q, want changed, implement", id, n.Recheck, n.BackTo)
		}
	}
	if m := byID["tasks/move"]; !slices.Equal(m.Acceptance, []string{"accept"}) || len(m.Generated) != 0 {
		t.Errorf("move acceptance %v generated %v, want [accept] and none", m.Acceptance, m.Generated)
	}
	for _, id := range wantTasks {
		if byID["tasks/"+id].Gate == "pointer-contract" {
			t.Errorf("tasks has a pointer-contract gate")
		}
	}

	turns := map[string]struct {
		sets string
		def  int
	}{
		"proposal-turns": {"proposal.turns", 40}, "spec-turns": {"spec.turns", 40},
		"conformance-turns": {"conformance.turns", 15}, "plan-turns": {"plan.turns", 40},
		"reuse-review-turns": {"reuse-review.turns", 15}, "retro-turns": {"retro.turns", 40},
		"implementer-turns":     {"tasks.implement.turns", 60},
		"spec-compliance-turns": {"tasks.implement.spec-compliance.turns", 30},
		"simplicity-turns":      {"tasks.implement.simplicity.turns", 30},
		"quality-turns":         {"tasks.implement.quality.turns", 30},
	}
	timeouts := map[string]struct {
		sets string
		def  string
	}{
		"proposal-timeout": {"proposal.timeout", "30m"}, "spec-timeout": {"spec.timeout", "30m"},
		"conformance-timeout": {"conformance.timeout", "20m"}, "plan-timeout": {"plan.timeout", "30m"},
		"reuse-review-timeout": {"reuse-review.timeout", "10m"}, "retro-timeout": {"retro.timeout", "30m"},
		"implementer-timeout":     {"tasks.implement.timeout", "30m"},
		"spec-compliance-timeout": {"tasks.implement.spec-compliance.timeout", "15m"},
		"simplicity-timeout":      {"tasks.implement.simplicity.timeout", "15m"},
		"quality-timeout":         {"tasks.implement.quality.timeout", "15m"},
	}
	if len(g.Params) != len(turns)+len(timeouts) {
		t.Errorf("the graph has %d parameters, want %d", len(g.Params), len(turns)+len(timeouts))
	}
	for name, w := range turns {
		p, ok := g.Params[name]
		if !ok || p.Kind != schema.ParamCount || p.Default != w.def || p.Sets != w.sets {
			t.Errorf("param %s = %+v (present %v), want count default %d sets %s", name, p, ok, w.def, w.sets)
		}
	}
	for name, w := range timeouts {
		p, ok := g.Params[name]
		if !ok || p.Kind != schema.ParamDuration || p.Default != w.def || p.Sets != w.sets {
			t.Errorf("param %s = %+v (present %v), want duration default %s sets %s", name, p, ok, w.def, w.sets)
		}
	}
}

// The graphs that build a product serve the three build realms (change 2026-12-17-go-only-accept): a project with no web
// leaf, an API alone or a Go tool, is not refused at start.
func TestTheSoftwareGraphsServeEveryBuildRealm(t *testing.T) {
	want := []string{"midgard-react", "helheim-go", "nidavellir-go"}
	for _, name := range []string{"software", "software-scenarios", "software-checks-once"} {
		res := mustResolve(t, name, nil, nil)
		got := slices.Clone(res.Serves)
		slices.Sort(got)
		if w := slices.Sorted(slices.Values(want)); !slices.Equal(got, w) {
			t.Errorf("%s serves %v, want %v", name, res.Serves, want)
		}
	}
}

// The change graph serves the three build realms too (change 2026-12-25-changes-across-repositories, T001), and so does
// change-small, which is the change graph for a small change: a change to an API or to a website is not refused at start.
func TestTheChangeGraphServesEveryBuildRealm(t *testing.T) {
	want := []string{"helheim-go", "midgard-react", "nidavellir-go"}
	for _, name := range []string{"change", "change-small"} {
		got := slices.Clone(mustResolve(t, name, nil, nil).Serves)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s serves %v, want %v", name, got, want)
		}
	}
}

// The change-small graph is the change graph for a small change: a proposal, then a plan written from the proposal
// alone, then the same task loop, grade and retro. It has no spec, conformance, spec gate, spec documents or reuse
// review, and the plan step reads no spec (the input is unbound), so the proposal's success criteria are the
// requirements. Everything it keeps is the change graph's, node for node, but for parts: true at ready: a small change is one
// repository's.
func TestTheChangeSmallGraphIsTheChangeGraphWithoutTheSpecStages(t *testing.T) {
	change, small := parseGraphPart(t, "change"), parseGraphPart(t, "change-small")
	if small.Name != "change-small" || small.Version != "0.1.0" || small.Schema != change.Schema ||
		!slices.Equal(small.Serves, change.Serves) || small.DesignInput {
		t.Errorf("graph = %s %s schema %d serves %v design_input %v, want change-small 0.1.0, the change graph's schema and realms, and no design_input",
			small.Name, small.Version, small.Schema, small.Serves, small.DesignInput)
	}
	var ids []string
	byID, changeByID := map[string]schema.PartNode{}, map[string]schema.PartNode{}
	for _, n := range small.Nodes {
		ids = append(ids, n.ID)
		byID[n.ID] = n
	}
	for _, n := range change.Nodes {
		if n.ID == "ready" {
			n.Parts = false // TestOnlyChangeAsksForParts
		}
		changeByID[n.ID] = n
	}
	wantIDs := []string{"proposal", "proposal-gate", "proposal-docs", "plan", "plan-docs", "ready", "plan-gate", "tasks", "grade", "retro"}
	if !slices.Equal(ids, wantIDs) {
		t.Fatalf("node ids = %v, want %v", ids, wantIDs)
	}
	for _, id := range slices.DeleteFunc(slices.Clone(wantIDs), func(id string) bool { return id == "plan" }) {
		if !reflect.DeepEqual(byID[id], changeByID[id]) {
			t.Errorf("node %s differs from the change graph's:\n small  %+v\n change %+v", id, byID[id], changeByID[id])
		}
	}
	if p := byID["plan"]; p.Step != "jormungandr/change-plan" || !reflect.DeepEqual(p.Unbind, []string{"spec"}) || len(p.Bind) != 0 {
		t.Errorf("plan = step %q unbind %v bind %v, want jormungandr/change-plan unbinding [spec]", p.Step, p.Unbind, p.Bind)
	}
	for _, id := range []string{"spec", "conformance", "spec-gate", "spec-docs", "reuse-review"} {
		if _, ok := byID[id]; ok {
			t.Errorf("the small graph has the node %s", id)
		}
	}
	removed := 0
	for name, p := range change.Params {
		switch {
		case strings.HasPrefix(name, "spec-turns"), strings.HasPrefix(name, "spec-timeout"), strings.HasPrefix(name, "conformance-"), strings.HasPrefix(name, "reuse-review-"):
			removed++
			if _, ok := small.Params[name]; ok {
				t.Errorf("the small graph keeps the parameter %s of a node it does not have", name)
			}
		default:
			if got, ok := small.Params[name]; !ok || !reflect.DeepEqual(got, p) {
				t.Errorf("param %s = %+v (present %v), want the change graph's %+v", name, got, ok, p)
			}
		}
	}
	if removed != 6 || len(small.Params) != len(change.Params)-removed {
		t.Errorf("the small graph has %d parameters, the change graph %d, and %d are for the dropped nodes; want 6 dropped and the rest kept",
			len(small.Params), len(change.Params), removed)
	}
}
