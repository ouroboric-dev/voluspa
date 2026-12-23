// SPDX-FileCopyrightText: 2026 Bruno Guilhermo de Barros Valério
// SPDX-License-Identifier: AGPL-3.0-only

package voluspa

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ouroboric-dev/gungnir/process"
	"github.com/ouroboric-dev/gungnir/schema"
	"github.com/ouroboric-dev/jormungandr"
)

// softwareScenarios is the graph of change binding-contract-and-scenarios (backlog B-336, CS-T18): a copy of the
// library graph software with a binding API contract and scenarios that each task unblocks. It is a new graph, so
// that software does not change and both can be run and compared on the same brief.
const softwareScenarios = "software-scenarios"

// scenariosStep is the node of softwareScenarios that writes the scenarios. Its id is not the step's name, scenarios,
// because that is the name of the loop's built-in source (schema.SourceScenarios), and a node id may not be one.
const scenariosStep = "write-scenarios"

// jormungandrDir is the folder of the Jormungandr the build uses: the module go.mod pins, from the module cache, or
// the go.work copy when one is used. It holds the steps and the loops the graphs use. Under the Yggdrasil umbrella's
// go.work, the tests that resolve need its engine/jormungandr at go.mod's pin or later.
func jormungandrDir(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/ouroboric-dev/jormungandr").Output()
	dir := strings.TrimSpace(string(out))
	if err != nil || dir == "" {
		t.Fatalf("the folder of Jormungandr: %q, %v", dir, err)
	}
	return dir
}

// voluspaFS is this library as Odin reads it, with the graph files of edits in place of their own: graph name, its
// graph.yaml.
func voluspaFS(t *testing.T, edits map[string]string) fs.FS {
	t.Helper()
	files := fstest.MapFS{"library.yaml": {Data: []byte(readFileString(t, "library.yaml"))}}
	dirs, err := os.ReadDir("graphs")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		data := readGraphFile(t, d.Name())
		if e, ok := edits[d.Name()]; ok {
			data = e
		}
		files["graphs/"+d.Name()+"/graph.yaml"] = &fstest.MapFile{Data: []byte(data)}
	}
	return files
}

func readFileString(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// resolve flattens voluspa/<graph> through Gungnir's process package, as ygg run --graph does, with this library
// (edits in place) and Jormungandr (jormungandrDir), and the parameters run (--set) and factory (factory.yaml) give.
func resolve(t *testing.T, graph string, edits map[string]string, run map[string]string, factory map[string]any) (*process.Resolved, error) {
	t.Helper()
	return process.Resolve(process.Request{
		Graph: "voluspa/" + graph, Run: run, Factory: factory, Switches: jormungandr.Switches(),
		Libraries: map[string]process.Library{
			"voluspa":     {Name: "voluspa", FS: voluspaFS(t, edits), Local: true},
			"jormungandr": {Name: "jormungandr", FS: os.DirFS(jormungandrDir(t)), Local: true},
		},
	})
}

func mustResolve(t *testing.T, graph string, run map[string]string, factory map[string]any) *process.Resolved {
	t.Helper()
	res, err := resolve(t, graph, nil, run, factory)
	if err != nil {
		t.Fatalf("Resolve(voluspa/%s) = %v", graph, err)
	}
	return res
}

// flatNode is the node id of the flat graph g, bodies included.
func flatNode(t *testing.T, g *schema.Graph, id string) schema.Node {
	t.Helper()
	for _, n := range g.All() {
		if n.ID == id {
			return n
		}
	}
	t.Fatalf("the flat graph has no node %q", id)
	return schema.Node{}
}

func flatIDs(nodes []schema.Node) []string {
	var ids []string
	for _, n := range nodes {
		ids = append(ids, n.ID)
	}
	return ids
}

// TestSoftwareScenariosValidatesAndLoads: the graph parses against Gungnir's graph schema under its own name and
// version, and ygg run --graph voluspa/software-scenarios finds it and flattens it with Jormungandr (jormungandrDir).
// The flat graph is software's, with the contract and its publication after the spec's, the scenarios step, its
// publication and its approval point after the UI design, plan-bound in the plan node, and the loop
// implement-scenarios, whose move runs the scenarios with the acceptance check.
func TestSoftwareScenariosValidatesAndLoads(t *testing.T) {
	g := parseGraphPart(t, softwareScenarios)
	if g.Name != softwareScenarios || g.Version != "0.1.0" {
		t.Errorf("graph = %s %s, want %s 0.1.0", g.Name, g.Version, softwareScenarios)
	}

	res := mustResolve(t, softwareScenarios, nil, nil)
	plain := mustResolve(t, "software", nil, nil)
	if res.Name != softwareScenarios || res.Flat.Name != softwareScenarios || !res.DesignInput ||
		!slices.Equal(res.Serves, plain.Serves) {
		t.Errorf("resolved %s (flat %s), design input %v, serves %v; want %s, design input, serves %v", res.Name,
			res.Flat.Name, res.DesignInput, res.Serves, softwareScenarios, plain.Serves)
	}

	want := flatIDs(plain.Flat.Nodes)
	at := slices.Index(want, "spec-docs") + 1
	want = slices.Insert(want, at, "contract", "contract-docs")
	at = slices.Index(want, "ui-docs") + 1
	want = slices.Insert(want, at, scenariosStep, "scenarios-docs", "scenarios-gate")
	if got := flatIDs(res.Flat.Nodes); !slices.Equal(got, want) {
		t.Errorf("flat nodes = %v, want %v", got, want)
	}
	if got, want := flatIDs(flatNode(t, res.Flat, "tasks").Body), flatIDs(flatNode(t, plain.Flat, "tasks").Body); !slices.Equal(got, want) {
		t.Errorf("tasks body = %v, want software's %v", got, want)
	}

	var contracts, scenarios []string
	for _, n := range res.Flat.All() {
		switch schema.Contract(n.Output) {
		case schema.ContractAPI:
			contracts = append(contracts, n.ID)
		case schema.ContractScenarios:
			scenarios = append(scenarios, n.ID)
		}
	}
	if !slices.Equal(contracts, []string{"contract"}) || !slices.Equal(scenarios, []string{scenariosStep}) {
		t.Errorf("the nodes that write %s are %v and those that write %s %v; want [contract] and [%s]",
			schema.ContractAPI, contracts, schema.ContractScenarios, scenarios, scenariosStep)
	}

	if s := flatNode(t, res.Flat, scenariosStep); s.Kind != schema.KindAgent || !slices.Contains(s.Input, "contract") ||
		!slices.Contains(s.Input, schema.SourceScenarioSteps) || !slices.Contains(s.Input, "ui-design") {
		t.Errorf("%s = kind %s, input %v; want an agent that reads contract, %s and ui-design", scenariosStep, s.Kind,
			s.Input, schema.SourceScenarioSteps)
	}
	for id, from := range map[string]string{"contract-docs": "contract", "scenarios-docs": scenariosStep} {
		if n := flatNode(t, res.Flat, id); n.Kind != schema.KindPublish || n.From != from || n.To != "docs" {
			t.Errorf("%s = %s from %q to %q, want publish from %s to docs", id, n.Kind, n.From, n.To, from)
		}
	}
	if n := flatNode(t, res.Flat, "scenarios-gate"); n.Kind != schema.KindGate || string(n.Gate) != "scenarios" ||
		n.Reruns != scenariosStep {
		t.Errorf("scenarios-gate = %s %q reruns %q, want gate scenarios that re-runs %s", n.Kind, n.Gate, n.Reruns,
			scenariosStep)
	}
	if p := flatNode(t, res.Flat, "plan"); !slices.Contains(p.Input, "contract") ||
		!slices.Contains(p.Input, scenariosStep) || schema.Contract(p.Output) != schema.ContractPlan {
		t.Errorf("plan = input %v output %s, want plan-bound's: reads contract and %s, writes %s", p.Input, p.Output,
			scenariosStep, schema.ContractPlan)
	}
	impl := flatNode(t, res.Flat, "implement")
	if !impl.Scenarios || !slices.Contains(impl.Input, schema.SourceScenarios) {
		t.Errorf("implement = scenarios %v input %v, want implement-scenarios: scenarios true, reads %s",
			impl.Scenarios, impl.Input, schema.SourceScenarios)
	}
	if m := flatNode(t, res.Flat, "move"); !slices.Equal(m.Acceptance, []string{"accept", "scenarios"}) {
		t.Errorf("move acceptance = %v, want [accept scenarios]", m.Acceptance)
	}
}

// TestTheScenariosStepIsNotNamedScenarios: the node that uses the step scenarios is write-scenarios, and no node of
// the graph is named scenarios, the loop's built-in source. The same graph with the step's node named scenarios is
// refused when it loads.
func TestTheScenariosStepIsNotNamedScenarios(t *testing.T) {
	var uses []string
	walk(parseGraphPart(t, softwareScenarios).Nodes, func(n schema.PartNode) {
		if n.ID == schema.SourceScenarios {
			t.Errorf("a node of %s is named %s, the name of a built-in source", softwareScenarios, n.ID)
		}
		if n.Step == "jormungandr/scenarios" {
			uses = append(uses, n.ID)
		}
	})
	if !slices.Equal(uses, []string{scenariosStep}) {
		t.Errorf("the nodes that use jormungandr/scenarios are %v, want [%s]", uses, scenariosStep)
	}

	// The node's id, and every key that names it, but not the parameters' names.
	renamed := readGraphFile(t, softwareScenarios)
	for _, key := range []string{"id: ", "from: ", "reruns: ", "sets: ", planScenariosInput + ": "} {
		renamed = strings.ReplaceAll(renamed, key+scenariosStep, key+schema.SourceScenarios)
	}
	_, err := resolve(t, softwareScenarios, map[string]string{softwareScenarios: renamed}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "node "+schema.SourceScenarios+": the id is a built-in source's name") {
		t.Errorf("%s with the scenarios step's node named %s: err = %v; want a refusal of the id as a built-in "+
			"source's name", softwareScenarios, schema.SourceScenarios, err)
	}
}

// planScenariosInput is plan-bound's input that reads the scenarios: the output of the node a graph binds to it.
const planScenariosInput = "feature-scenarios"

// planScenariosBind lists what is wrong with how the graph text binds the plan node's input feature-scenarios: it
// must bind it, by name, to the one node that writes ygg.scenarios/v1, so that the flat plan node reads that node.
func planScenariosBind(t *testing.T, text string) []string {
	t.Helper()
	g, err := schema.ParseGraphPart("graphs/"+softwareScenarios+"/graph.yaml", []byte(text))
	if err != nil {
		return []string{fmt.Sprintf("the graph does not parse: %v", err)}
	}
	var problems []string
	var plan *schema.PartNode
	walk(g.Nodes, func(n schema.PartNode) {
		if n.ID == "plan" {
			plan = &n
		}
	})
	if plan == nil {
		return []string{"the graph has no node plan"}
	}
	if slices.Contains(plan.Unbind, planScenariosInput) {
		problems = append(problems, fmt.Sprintf("plan binds %s to null", planScenariosInput))
	}
	res, err := resolve(t, softwareScenarios, map[string]string{softwareScenarios: text}, nil, nil)
	if err != nil {
		return append(problems, fmt.Sprintf("the graph does not resolve: %v", err))
	}
	var writers []string
	for _, n := range res.Flat.All() {
		if schema.Contract(n.Output) == schema.ContractScenarios {
			writers = append(writers, n.ID)
		}
	}
	if len(writers) != 1 {
		return append(problems, fmt.Sprintf("the nodes that write %s are %v, want one", schema.ContractScenarios, writers))
	}
	if got := plan.Bind[planScenariosInput]; got != writers[0] {
		problems = append(problems, fmt.Sprintf("plan binds %s to %q, want %s, the node that writes %s",
			planScenariosInput, got, writers[0], schema.ContractScenarios))
	}
	if in := flatNode(t, res.Flat, "plan").Input; !slices.Contains(in, writers[0]) {
		problems = append(problems, fmt.Sprintf("the flat plan's input %v does not read %s", in, writers[0]))
	}
	return problems
}

// TestThePlanReadsTheScenarios: the plan node binds plan-bound's input feature-scenarios to the one node that writes
// ygg.scenarios/v1, write-scenarios, so the plan names in each task the scenarios it unblocks (CS-T12b). The check
// finds a null bind and a bind to another node: conformance, which resolves (Gungnir does not type a bind), and
// contract, which the resolution refuses, as plan already reads it by name.
func TestThePlanReadsTheScenarios(t *testing.T) {
	text := readGraphFile(t, softwareScenarios)
	for _, p := range planScenariosBind(t, text) {
		t.Error(p)
	}
	bind := "bind: {" + planScenariosInput + ": " + scenariosStep + "}"
	if strings.Count(text, bind) != 1 {
		t.Fatalf("the graph holds %q %d times, want once", bind, strings.Count(text, bind))
	}
	for name, other := range map[string]string{
		"a null bind":                    "bind: {" + planScenariosInput + ": null}",
		"a bind to the conformance node": "bind: {" + planScenariosInput + ": conformance}",
		"a bind to the contract node":    "bind: {" + planScenariosInput + ": contract}",
	} {
		if len(planScenariosBind(t, strings.Replace(text, bind, other, 1))) == 0 {
			t.Errorf("%s: the check finds nothing", name)
		}
	}
}

// TestTheScenariosTimeoutReachesTheLoop: the graph parameter scenarios-timeout, a duration of 15m, sets the loop
// node's param scenarios-timeout, the scenarios rung's time limit: unset, the flat loop has 15m, Gungnir's
// DefaultScenariosTimeout; --set and factory.yaml each reach it.
func TestTheScenariosTimeoutReachesTheLoop(t *testing.T) {
	p, ok := parseGraphPart(t, softwareScenarios).Params["scenarios-timeout"]
	if !ok || p.Kind != schema.ParamDuration || fmt.Sprint(p.Default) != "15m" ||
		p.Sets != "tasks.implement.scenarios-timeout" {
		t.Errorf("param scenarios-timeout = %+v (present %v), want duration, default 15m, sets "+
			"tasks.implement.scenarios-timeout", p, ok)
	}
	for _, c := range []struct {
		name    string
		run     map[string]string
		factory map[string]any
		want    schema.Duration
	}{
		{"unset", nil, nil, schema.Duration(15 * time.Minute)},
		{"--set", map[string]string{"scenarios-timeout": "25m"}, nil, schema.Duration(25 * time.Minute)},
		{"factory.yaml", nil, map[string]any{"scenarios-timeout": "40m"}, schema.Duration(40 * time.Minute)},
	} {
		res := mustResolve(t, softwareScenarios, c.run, c.factory)
		if got := flatNode(t, res.Flat, "implement").ScenariosTimeout; got != c.want {
			t.Errorf("%s: the loop's scenarios_timeout = %v, want %v", c.name, time.Duration(got), time.Duration(c.want))
		}
	}
	if schema.DefaultScenariosTimeout != schema.Duration(15*time.Minute) {
		t.Errorf("Gungnir's DefaultScenariosTimeout is %v, and the param's default 15m no longer matches it",
			time.Duration(schema.DefaultScenariosTimeout))
	}
}

// softwareScenariosChanges are the changes softwareScenarios makes to software, in the order they appear: each is
// the text the copy holds and the text software holds in its place. Each appears once in the copy.
var softwareScenariosChanges = []struct{ copy, software string }{
	{"\nname: software-scenarios\n", "\nname: software\n"},
	{"  conformance-turns: {kind: count, default: 15, min: 1, max: 200, sets: conformance.turns}\n" +
		"  contract-turns: {kind: count, default: 40, min: 1, max: 200, sets: contract.turns}\n",
		"  conformance-turns: {kind: count, default: 15, min: 1, max: 200, sets: conformance.turns}\n"},
	{"  ui-screen-turns: {kind: count, default: 30, min: 1, max: 200, sets: ui-design.ui-screen.turns}\n" +
		"  write-scenarios-turns: {kind: count, default: 40, min: 1, max: 200, sets: write-scenarios.turns}\n",
		"  ui-screen-turns: {kind: count, default: 30, min: 1, max: 200, sets: ui-design.ui-screen.turns}\n"},
	{"  conformance-timeout: {kind: duration, default: 20m, sets: conformance.timeout}\n" +
		"  contract-timeout: {kind: duration, default: 30m, sets: contract.timeout}\n",
		"  conformance-timeout: {kind: duration, default: 20m, sets: conformance.timeout}\n"},
	{"  ui-screen-timeout: {kind: duration, default: 15m, sets: ui-design.ui-screen.timeout}\n" +
		"  write-scenarios-timeout: {kind: duration, default: 30m, sets: write-scenarios.timeout}\n",
		"  ui-screen-timeout: {kind: duration, default: 15m, sets: ui-design.ui-screen.timeout}\n"},
	{"  quality-timeout: {kind: duration, default: 15m, sets: tasks.implement.quality.timeout}\n" +
		"  # The scenarios rung's time limit: the build and start of the whole product and every scenario that is due.\n" +
		"  scenarios-timeout: {kind: duration, default: 15m, sets: tasks.implement.scenarios-timeout}\n",
		"  quality-timeout: {kind: duration, default: 15m, sets: tasks.implement.quality.timeout}\n"},
	{"    to: docs\n" +
		"  # The API's whole contract, from the approved spec: one OpenAPI document that every task builds and no task\n" +
		"  # changes. contract-docs publishes it to docs/contract/openapi.yaml.\n" +
		"  - id: contract\n" +
		"    step: jormungandr/contract\n" +
		"  - id: contract-docs\n" +
		"    kind: publish\n" +
		"    from: contract\n" +
		"    to: docs\n" +
		"  - graph: voluspa/ui-design\n",
		"    to: docs\n" +
			"  - graph: voluspa/ui-design\n"},
	{"  - graph: voluspa/ui-design\n" +
		"  # The product's scenarios, from the spec, the contract and the UI design: feature files whose scenarios each\n" +
		"  # task unblocks. The node is not named scenarios, the loop's built-in source. scenarios-docs publishes them to\n" +
		"  # docs/scenarios/. The approval point scenarios shows them beside the contract; a rejection writes them again.\n" +
		"  - id: write-scenarios\n" +
		"    step: jormungandr/scenarios\n" +
		"  - id: scenarios-docs\n" +
		"    kind: publish\n" +
		"    from: write-scenarios\n" +
		"    to: docs\n" +
		"  - id: scenarios-gate\n" +
		"    kind: gate\n" +
		"    gate: scenarios\n" +
		"    reruns: write-scenarios\n",
		"  - graph: voluspa/ui-design\n"},
	{"    step: jormungandr/plan-bound\n    bind: {feature-scenarios: write-scenarios}\n", "    step: jormungandr/plan\n"},
	{"        loop: jormungandr/implement-scenarios\n", "        loop: jormungandr/implement\n"},
	{"        acceptance: [accept, scenarios]\n", "        acceptance: [accept]\n"},
}

// softwareScenariosDrift lists how softwareScenarios' body (the graph with no header) differs from software's: a
// change of softwareScenariosChanges it lacks or makes twice, and any other difference.
func softwareScenariosDrift(body, softwareBody string) []string {
	body = "\n" + body
	for _, c := range softwareScenariosChanges {
		if n := strings.Count(body, c.copy); n != 1 {
			return []string{fmt.Sprintf("graphs/%s/graph.yaml holds %q %d times, want once", softwareScenarios, c.copy, n)}
		}
		body = strings.Replace(body, c.copy, c.software, 1)
	}
	if got := body[1:]; got != softwareBody {
		return []string{fmt.Sprintf("graphs/%s/graph.yaml differs from graphs/software/graph.yaml in more than its "+
			"header and the nodes and parameters of the contract and the scenarios: copy the change to software here, "+
			"or make it in a new graph\n--- %s as software:\n%s--- software:\n%s", softwareScenarios,
			softwareScenarios, got, softwareBody)}
	}
	return nil
}

// TestSoftwareScenariosIsACopyOfSoftware: the graph is the library graph software byte for byte, but for its header
// and the changes of softwareScenariosChanges. Its header says where it came from, at which commit, and why; then it
// keeps software's own header.
func TestSoftwareScenariosIsACopyOfSoftware(t *testing.T) {
	head, body := header(readGraphFile(t, softwareScenarios))
	softwareHead, softwareBody := header(readGraphFile(t, "software"))
	for _, want := range []string{"voluspa/software", "B-336", "binding-contract-and-scenarios",
		"software_scenarios_test.go"} {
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
	for _, p := range softwareScenariosDrift(body, softwareBody) {
		t.Error(p)
	}
}

// TestTheSoftwareScenariosDriftTestFailsOnDrift proves the drift test: a change to either graph that is not one of
// software-scenarios' is found, and so is a copy that loses one of its changes.
func TestTheSoftwareScenariosDriftTestFailsOnDrift(t *testing.T) {
	_, body := header(readGraphFile(t, softwareScenarios))
	_, softwareBody := header(readGraphFile(t, "software"))
	for _, c := range []struct{ name, which, old, new string }{
		{"software changes its version", "software", "version: 0.1.0", "version: 0.2.0"},
		{"software-scenarios changes its version", softwareScenarios, "version: 0.1.0", "version: 0.2.0"},
		{"software changes a default", "software", "default: 60", "default: 70"},
		{"software-scenarios changes a default", softwareScenarios, "default: 60", "default: 70"},
		{"software gains a node", "software", "  - id: grade\n", "  - id: extra\n    kind: grade\n  - id: grade\n"},
		{"software-scenarios gains a node", softwareScenarios, "  - id: grade\n",
			"  - id: extra\n    kind: grade\n  - id: grade\n"},
		{"software-scenarios changes the move's timeout", softwareScenarios, "timeout: 25m", "timeout: 30m"},
		{"software-scenarios loses the contract", softwareScenarios, "  - id: contract\n    step: jormungandr/contract\n", ""},
		{"software-scenarios uses plan", softwareScenarios, "jormungandr/plan-bound", "jormungandr/plan"},
		{"software-scenarios loses the plan's bind", softwareScenarios,
			"    bind: {feature-scenarios: write-scenarios}\n", ""},
		{"software-scenarios binds the plan's scenarios to null", softwareScenarios,
			"{feature-scenarios: write-scenarios}", "{feature-scenarios: null}"},
		{"software-scenarios binds the plan's scenarios to the contract", softwareScenarios,
			"{feature-scenarios: write-scenarios}", "{feature-scenarios: contract}"},
		{"software-scenarios uses implement", softwareScenarios, "jormungandr/implement-scenarios", "jormungandr/implement"},
		{"software-scenarios loses the scenarios acceptance", softwareScenarios, "[accept, scenarios]", "[accept]"},
		{"software-scenarios names the step scenarios", softwareScenarios, "  - id: write-scenarios\n",
			"  - id: scenarios\n"},
		{"software-scenarios' scenarios gate re-runs the contract", softwareScenarios, "reruns: write-scenarios",
			"reruns: contract"},
		{"software-scenarios changes scenarios-timeout's default", softwareScenarios,
			"default: 15m, sets: tasks.implement.scenarios-timeout", "default: 20m, sets: tasks.implement.scenarios-timeout"},
		{"software gains the param scenarios-timeout", "software", "params:\n",
			"params:\n  scenarios-timeout: {kind: duration, default: 15m, sets: tasks.implement.scenarios-timeout}\n"},
	} {
		b, s := body, softwareBody
		target := &s
		if c.which == softwareScenarios {
			target = &b
		}
		if !strings.Contains(*target, c.old) {
			t.Fatalf("%s: the text %q is not in %s's graph.yaml", c.name, c.old, c.which)
		}
		*target = strings.Replace(*target, c.old, c.new, 1)
		if got := softwareScenariosDrift(b, s); len(got) == 0 {
			t.Errorf("%s: the drift test finds nothing", c.name)
		}
	}
}

// softwareSHA256 is the SHA-256 of graphs/software/graph.yaml's bytes, the graph the copies come from.
const softwareSHA256 = "fed867f2b142caeb1964acd6e42f54fa6801904af8338a3a886dd865799a743f"

// existingGraphs are the graph files that were in Voluspa before software-scenarios, with the SHA-256 of their bytes;
// and for those ygg run runs, the SHA-256 of the flat graph they resolve to with Jormungandr (jormungandrDir), the
// fingerprint's flat_sha256 (process library spec §3.8). Adding software-scenarios changes none of them. A change of
// one of these graphs, or of a Jormungandr part one of them uses, is a change of its own, which moves its pin here.
var existingGraphs = []struct{ file, graph, sha256, flat string }{
	{"graphs/software/graph.yaml", "software", softwareSHA256,
		"78b1a61cddf3fc8781d64ea3eac1d6909a3b25c894fc5c1539ef3c004dfc39c0"},
	{"graphs/software-checks-once/graph.yaml", checksOnce,
		"5797ac872bf0ca5f60bd5ea6ecf9fd1e62f96be27c4b5460c4c289fb295ee9e0",
		"c3a59224235ce5a9d71e48ed143a944b717c8ee77e4c6cf5ad28cd3e695d8d69"},
	{"graphs/change/graph.yaml", "change",
		"91ed62837bf54eb5fc6833877f69b52c04497f93a7c10c958b85476fa6b9c0de",
		"84506ad61d47a5e931478fd1d91abf77126400a7c672566e16229676a12e3b99"},
	{"graphs/ui-design/graph.yaml", "", "a3ee28fedc11877dd3b8af3bdc0596df30786641f8cfda4125f99b199acb2fb9", ""},
	{"software/graph.yaml", "", "1180317cfc0998da88eced5c590d6ce3ba493f4c358122b73318e194e815af6f", ""},
}

// TestTheExistingGraphsDoNotChange: software, software-checks-once, change, ui-design and the legacy pack's graph
// keep their bytes, and the graphs ygg run runs keep their flat graph.
func TestTheExistingGraphsDoNotChange(t *testing.T) {
	for _, g := range existingGraphs {
		sum := sha256.Sum256([]byte(readFileString(t, filepath.FromSlash(g.file))))
		if got := hex.EncodeToString(sum[:]); got != g.sha256 {
			t.Errorf("%s changed: sha256 %s, pinned %s", g.file, got, g.sha256)
		}
		if g.graph == "" {
			continue
		}
		if got := mustResolve(t, g.graph, nil, nil).Record.FlatSHA256; got != g.flat {
			t.Errorf("voluspa/%s resolves to another flat graph: flat_sha256 %s, pinned %s", g.graph, got, g.flat)
		}
	}
}

// copiedFrom lists what is wrong with the Voluspa commit a copy's header names: it names none, or more than one; this
// repository's history does not hold it; or graphs/software/graph.yaml at that commit is not software's pinned bytes.
func copiedFrom(head string) []string {
	commits := regexp.MustCompile(`\b[0-9a-f]{40}\b`).FindAllString(head, -1)
	if len(commits) != 1 {
		return []string{fmt.Sprintf("the header names %d Voluspa commits (40 hex), want one", len(commits))}
	}
	data, err := exec.Command("git", "show", commits[0]+":graphs/software/graph.yaml").Output()
	if err != nil {
		return []string{fmt.Sprintf("graphs/software/graph.yaml at the commit %s cannot be read: %v", commits[0], err)}
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != softwareSHA256 {
		return []string{fmt.Sprintf("graphs/software/graph.yaml at the commit %s is not software as it is pinned "+
			"(sha256 %s): name the commit the copy was made from", commits[0], softwareSHA256)}
	}
	return nil
}

// TestTheCopiesNameTheCommitTheyCameFrom: the header of each copy of software names a Voluspa commit whose
// graphs/software/graph.yaml is software's pinned bytes. A commit no history holds, one whose software differs, and a
// header that names two commits are each found. It reads the history, so it skips in a shallow clone (CI's checkout).
func TestTheCopiesNameTheCommitTheyCameFrom(t *testing.T) {
	out, err := exec.Command("git", "rev-parse", "--is-shallow-repository").Output()
	if err != nil {
		t.Fatalf("git rev-parse --is-shallow-repository: %v", err)
	}
	if strings.TrimSpace(string(out)) == "true" {
		t.Skip("the clone is shallow: it holds no commit a header names")
	}
	for _, name := range []string{softwareScenarios, checksOnce} {
		head, _ := header(readGraphFile(t, name))
		for _, p := range copiedFrom(head) {
			t.Errorf("graphs/%s: %s", name, p)
		}
	}
	for name, head := range map[string]string{
		"forty zeros":                     "# at the Voluspa commit 0000000000000000000000000000000000000000\n",
		"a commit whose software differs": "# at the Voluspa commit dbce79072bc9af3c885cce04dc63c7346ce8bab3\n",
		"two commits":                     "# da37a4b09d2c4a538795506343db578c9c3fcbc7 or dbce79072bc9af3c885cce04dc63c7346ce8bab3\n",
	} {
		if len(copiedFrom(head)) == 0 {
			t.Errorf("%s: the check finds nothing", name)
		}
	}
}
