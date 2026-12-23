// SPDX-FileCopyrightText: 2026 Bruno Guilhermo de Barros Valério
// SPDX-License-Identifier: AGPL-3.0-only

package voluspa

import (
	"reflect"
	"slices"
	"testing"
)

// softwareWeb is the graph of change 2026-12-23-web-only-product (backlog B-592): software for a product that is only
// a web app.
const softwareWeb = "software-web"

// TestSoftwareWebIsSoftwareWithTheWebSpecStep: the graph is software's with the step web-spec in place of spec, for
// midgard-react alone. Every other node, and every parameter, is software's.
func TestSoftwareWebIsSoftwareWithTheWebSpecStep(t *testing.T) {
	g, soft := parseGraphPart(t, softwareWeb), parseGraphPart(t, "software")
	if g.Name != softwareWeb || g.Version != "0.1.0" || g.Schema != 3 || !g.DesignInput ||
		!slices.Equal(g.Serves, []string{"midgard-react"}) {
		t.Errorf("graph = %s %s schema %d serves %v design_input %v", g.Name, g.Version, g.Schema, g.Serves, g.DesignInput)
	}
	if !reflect.DeepEqual(g.Params, soft.Params) {
		t.Errorf("params = %v, want software's %v", g.Params, soft.Params)
	}

	res, plain := mustResolve(t, softwareWeb, nil, nil), mustResolve(t, "software", nil, nil)
	got, want := res.Flat.Nodes, plain.Flat.Nodes
	if !slices.Equal(flatIDs(got), flatIDs(want)) {
		t.Fatalf("nodes = %v, want %v", flatIDs(got), flatIDs(want))
	}
	for i := range got {
		if got[i].ID != "spec" && !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("node %s is not software's: %+v, want %+v", got[i].ID, got[i], want[i])
		}
	}
	steps := map[string]string{}
	for _, n := range g.Nodes {
		steps[n.ID] = n.Step
	}
	if steps["spec"] != "jormungandr/web-spec" {
		t.Errorf("the node spec uses %q, want jormungandr/web-spec", steps["spec"])
	}
	spec, was := flatNode(t, res.Flat, "spec"), flatNode(t, plain.Flat, "spec")
	if spec.MaxTurns != was.MaxTurns || spec.Timeout != was.Timeout || spec.Role != was.Role ||
		spec.Output != was.Output || !slices.Equal(spec.Input, was.Input) {
		t.Errorf("spec = %+v, want software's role, limits, inputs and output %+v", spec, was)
	}
}
