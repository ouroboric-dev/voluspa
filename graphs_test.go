// SPDX-FileCopyrightText: 2026 Bruno Guilhermo de Barros Valério
// SPDX-License-Identifier: AGPL-3.0-only

package voluspa

import (
	"os"
	"reflect"
	"slices"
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
	for _, name := range []string{"software", "ui-design", checksOnce, "software-contract"} {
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
