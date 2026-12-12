// SPDX-FileCopyrightText: 2026 Bruno Guilhermo de Barros Valério
// SPDX-License-Identifier: AGPL-3.0-only

package voluspa

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// checksOnce is the graph of change checks-run-once (backlog B-380): a copy of the library graph software whose land
// and move say recheck: changed. It is a new graph, so that software keeps running every check and both can be run and
// compared on the same brief.
const checksOnce = "software-checks-once"

// rechecking are the nodes of checksOnce that say recheck: changed, and the line that says it.
var (
	rechecking  = []string{"land", "move"}
	recheckLine = "        recheck: changed\n"
)

// header splits a graph file into its header, the comment lines before the first line that is not one, and the rest.
func header(data string) (head, rest string) {
	i := 0
	for i < len(data) && data[i] == '#' {
		end := strings.IndexByte(data[i:], '\n')
		if end < 0 {
			return data, ""
		}
		i += end + 1
	}
	return data[:i], data[i:]
}

func readGraphFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("graphs/" + name + "/graph.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestSoftwareChecksOnceValidatesAndLoads: the graph parses against Gungnir's graph schema, under its own name and
// version, and only its land and move say recheck, with changed.
func TestSoftwareChecksOnceValidatesAndLoads(t *testing.T) {
	g := parseGraphPart(t, checksOnce)
	if g.Name != checksOnce || g.Version != "0.1.0" {
		t.Errorf("graph = %s %s, want %s 0.1.0", g.Name, g.Version, checksOnce)
	}
	var got []string
	walk(g.Nodes, func(n schema.PartNode) {
		if n.Recheck == "" {
			return
		}
		got = append(got, n.ID)
		if n.Recheck != schema.RecheckChanged || n.Rechecks() != schema.RecheckChanged {
			t.Errorf("node %s says recheck %q, want %q", n.ID, n.Recheck, schema.RecheckChanged)
		}
	})
	if !slices.Equal(got, rechecking) {
		t.Errorf("the nodes that say recheck are %v, want %v", got, rechecking)
	}
}

// TestSoftwareChecksOnceIsACopyOfSoftware: the graph is the library graph software byte for byte, but for its header,
// its name, and the recheck line of land and move. A change to software that is not copied here, or one made here
// alone, fails this test.
func TestSoftwareChecksOnceIsACopyOfSoftware(t *testing.T) {
	head, body := header(readGraphFile(t, checksOnce))
	softwareHead, softwareBody := header(readGraphFile(t, "software"))

	// The header says where the graph came from, at which commit, and why; then it keeps software's own header.
	for _, want := range []string{"voluspa/software", "B-380", "recheck: changed"} {
		if !strings.Contains(head, want) {
			t.Errorf("the header does not name %q:\n%s", want, head)
		}
	}
	if !regexp.MustCompile(`\b[0-9a-f]{40}\b`).MatchString(head) {
		t.Errorf("the header names no Voluspa commit (40 hex):\n%s", head)
	}
	if !strings.HasSuffix(head, "#\n"+softwareHead) {
		t.Errorf("the header does not end with software's own header, after a line #:\n%s", head)
	}

	if n := strings.Count(body, recheckLine); n != len(rechecking) {
		t.Errorf("the graph holds %d lines %q, want %d", n, recheckLine, len(rechecking))
	}
	body = strings.ReplaceAll(body, recheckLine, "")
	body = strings.Replace(body, "name: "+checksOnce+"\n", "name: software\n", 1)
	if body != softwareBody {
		t.Errorf("graphs/%s/graph.yaml differs from graphs/software/graph.yaml in more than its header, its name and "+
			"recheck on %v: copy the change to software here, or make it in a new graph", checksOnce, rechecking)
	}
}

// TestTheExistingGraphsHaveNoRecheck: software, ui-design and the legacy pack's graph keep running every check again
// (change checks-run-once, Q1): none of their nodes says recheck.
func TestTheExistingGraphsHaveNoRecheck(t *testing.T) {
	for _, name := range []string{"software", "ui-design"} {
		walk(parseGraphPart(t, name).Nodes, func(n schema.PartNode) {
			if n.Recheck != "" {
				t.Errorf("graphs/%s: node %s says recheck %q", name, n.ID, n.Recheck)
			}
		})
	}
	var legacy func([]schema.Node)
	legacy = func(nodes []schema.Node) {
		for _, n := range nodes {
			if n.Recheck != "" {
				t.Errorf("%s/graph.yaml: node %s says recheck %q", softwareDir, n.ID, n.Recheck)
			}
			legacy(n.Body)
		}
	}
	legacy(loadGraph(t).Nodes)
}
