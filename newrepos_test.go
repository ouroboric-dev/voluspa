// SPDX-FileCopyrightText: 2026 Bruno Guilhermo de Barros Valério
// SPDX-License-Identifier: AGPL-3.0-only

package voluspa

import (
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
