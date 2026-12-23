// SPDX-FileCopyrightText: 2026 Bruno Guilhermo de Barros Valério
// SPDX-License-Identifier: AGPL-3.0-only

package voluspa

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ouroboric-dev/gungnir"
	"github.com/ouroboric-dev/gungnir/schema"
)

const softwareDir = "software"

func loadPack(t *testing.T) *schema.Pack {
	t.Helper()
	p, err := schema.LoadPack(softwareDir)
	if err != nil {
		t.Fatalf("LoadPack(%s) = %v", softwareDir, err)
	}
	return p
}

func loadGraph(t *testing.T) *schema.Graph {
	t.Helper()
	g, err := schema.LoadGraph(filepath.Join(softwareDir, "graph.yaml"))
	if err != nil {
		t.Fatalf("LoadGraph() = %v", err)
	}
	return g
}

// taskBody is the body of the graph's foreach, the loop every task runs; the grade and the retro come after it.
func taskBody(t *testing.T, g *schema.Graph) []schema.Node {
	t.Helper()
	for _, n := range g.Nodes {
		if n.Kind == schema.KindForeach {
			return n.Body
		}
	}
	t.Fatal("the graph has no foreach")
	return nil
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestTheSoftwarePackHoldsAGraphAndItsPromptsOnly(t *testing.T) {
	p := loadPack(t)
	if p.Name != "software" || p.Version != "0.1.0" || p.Graph != "graph.yaml" {
		t.Errorf("pack = %+v", p)
	}
	if p.HoldsRecipe() {
		t.Error("the software pack holds a recipe (checks, leaf, leaves, sandbox or services); a graph pack holds none")
	}
	// Spec §4.1: a run of this graph needs a design input, so Odin refuses one without it at start.
	if !p.DesignInput {
		t.Error("the software pack does not declare design_input")
	}
	if g := loadGraph(t); g.Schema != 2 {
		t.Errorf("graph schema = %d, want 2", g.Schema)
	}
	if got := names(t, softwareDir); !slices.Equal(got, []string{"graph.yaml", "pack.yaml", "prompts"}) {
		t.Errorf("software/ holds %v, want graph.yaml, pack.yaml and prompts/", got)
	}
	want := []string{"conformance.md", "design.md", "plan.md", "retro.md", "reuse-review.md", "reviewer-quality.md", "reviewer-simplicity.md", "reviewer-spec.md", "spec.md", "ui-outline.md", "ui-recipes.md", "ui-screen.md"}
	if got := names(t, filepath.Join(softwareDir, "prompts")); !slices.Equal(got, want) {
		t.Errorf("software/prompts/ holds %v, want %v", got, want)
	}
}

func TestEveryFolderWithAPackIsAGraphPack(t *testing.T) {
	var graphs int
	for _, name := range names(t, ".") {
		if _, err := os.Stat(filepath.Join(name, "pack.yaml")); err != nil {
			continue
		}
		graphs++
		p, err := schema.LoadPack(name)
		if err != nil {
			t.Errorf("LoadPack(%s) = %v", name, err)
			continue
		}
		if p.Name != name || p.Graph == "" || p.HoldsRecipe() {
			t.Errorf("%s holds the pack %+v; a folder here is a graph pack named as the folder", name, p)
		}
	}
	if graphs == 0 {
		t.Error("no folder holds a pack")
	}
}

func TestTheGraphHasTheStagesOfSpecSection42InOrder(t *testing.T) {
	g := loadGraph(t)
	var ids []string
	for _, n := range g.Nodes {
		ids = append(ids, n.ID)
	}
	want := "design,design-gate,design-docs,spec,conformance,spec-gate,spec-docs,ui-outline,ui-recipes,ui-design,ui-gate,ui-docs,plan,reuse-review,plan-docs,reuse-docs,ready,leaves,plan-gate,tasks,grade,retro"
	if strings.Join(ids, ",") != want {
		t.Errorf("nodes = %v", ids)
	}
	by := map[string]schema.Node{}
	for _, n := range g.Nodes {
		by[n.ID] = n
	}
	if by["conformance"].Reviews != "spec" || by["spec-gate"].DeviationFrom != "conformance" || by["spec-gate"].Reruns != "spec" ||
		by["reuse-review"].Reviews != "plan" || by["ready"].BackTo != "plan" || by["plan-gate"].Reruns != "plan" {
		t.Errorf("the spec stage and the plan stage are not wired as spec §4.2 says: %+v", by)
	}
	if !slices.Contains(by["reuse-review"].Skills, "ponytail-review") {
		t.Error("the reuse review does not load the Ponytail skill")
	}
	// A planner works in a scratch workspace and publishes after its gate; none touches a leaf.
	for _, id := range []string{"design", "spec", "conformance", "ui-outline", "ui-recipes", "plan", "reuse-review"} {
		if !by[id].Scratch || by[id].Repo != "" {
			t.Errorf("%s is not a scratch agent", id)
		}
	}
	for id, from := range map[string]string{"design-docs": "design", "spec-docs": "spec", "ui-docs": "ui-design", "plan-docs": "plan", "reuse-docs": "reuse-review"} {
		if by[id].From != from || by[id].To != "docs" {
			t.Errorf("%s publishes %s to %q, want %s to docs", id, by[id].From, by[id].To, from)
		}
	}
}

// Spec §4.2 (change ui-design-per-screen): after the spec and its gate, UI realms run the UI design in three stages: an
// outline, the recipes, and one session for each screen of the outline, joined by Odin into the one ygg.ui/v1 that the
// node ui-design holds, so the planner, the implementer and the reviewers read it as before.
func TestTheUIDesignStageRunsForUIRealmsOnlyAndThePlannerReadsIt(t *testing.T) {
	g := loadGraph(t)
	for _, id := range []string{"ui-outline", "ui-recipes", "ui-design"} {
		if g.Index(id) < 0 {
			t.Fatalf("the graph has no %s node", id)
		}
		if g.Index(id) < g.Index("spec-gate") || g.Index(id) > g.Index("plan") {
			t.Errorf("%s comes after the spec gate and before the plan", id)
		}
	}
	if !(g.Index("ui-outline") < g.Index("ui-recipes") && g.Index("ui-recipes") < g.Index("ui-design")) {
		t.Error("the UI design runs the outline, then the recipes, then the screens")
	}
	outline, recipes := g.Nodes[g.Index("ui-outline")], g.Nodes[g.Index("ui-recipes")]
	for _, n := range []schema.Node{outline, recipes} {
		if n.Kind != schema.KindAgent || n.When != schema.WhenUIRealm || n.Role != "planner" || !n.Scratch || n.Repo != "" {
			t.Errorf("%s = %+v; want a scratch planner that runs for a UI realm only", n.ID, n)
		}
	}
	if outline.Prompt != "prompts/ui-outline.md" || recipes.Prompt != "prompts/ui-recipes.md" {
		t.Errorf("prompts = %q, %q", outline.Prompt, recipes.Prompt)
	}
	fan := g.Nodes[g.Index("ui-design")]
	if fan.Kind != schema.KindFanout || fan.Over != "ui-outline" || fan.Assemble != string(schema.ContractUI) || fan.Parallel != 1 || fan.Attempts < 2 || len(fan.Body) != 1 {
		t.Fatalf("ui-design = %+v; want a fanout over the outline, assembling ygg.ui/v1, one session at a time, with attempts", fan)
	}
	screen := fan.Body[0]
	if screen.ID != "ui-screen" || screen.Kind != schema.KindAgent || !screen.Scratch || screen.Role != "designer" || screen.Prompt != "prompts/ui-screen.md" || screen.When != "" {
		t.Errorf("the body = %+v; want the scratch designer ui-screen", screen)
	}
	// Every session of the stage is bounded by tokens and turns; the screen's limits are for one session (spec §7.4).
	for _, n := range []schema.Node{outline, recipes, screen} {
		if n.MaxTokens <= 0 || n.MaxTurns <= 0 || n.Timeout <= 0 {
			t.Errorf("%s sets max_tokens %d, max_turns %d, timeout %v; each needs all three", n.ID, n.MaxTokens, n.MaxTurns, time.Duration(n.Timeout))
		}
	}
	// Only the stage reads the design input, and only its outline carries the earlier designs whole; the screen session
	// is given its own earlier screen by Odin.
	for _, n := range g.All() {
		if !strings.HasPrefix(n.ID, "ui-") && (n.When != "" || slices.Contains(n.Input, schema.SourceDesignInput)) {
			t.Errorf("%s: only the UI design stage has a condition and reads the design input", n.ID)
		}
	}
	if !slices.Contains(g.Nodes[g.Index("plan")].Input, "ui-design") {
		t.Error("the planner does not read the UI design")
	}
}

// No graph of the pack gives one agent session the whole ygg.ui/v1 (spec §4.2): the single session of 2026-12-06 spent
// its tokens reasoning before it wrote anything, and a design is the join of the stages' answers.
func TestNoGraphGivesTheWholeUIDesignToOneSession(t *testing.T) {
	var graphs int
	for _, name := range names(t, ".") {
		if _, err := os.Stat(filepath.Join(name, "pack.yaml")); err != nil {
			continue
		}
		graphs++
		g, err := schema.LoadGraph(filepath.Join(name, "graph.yaml"))
		if err != nil {
			t.Errorf("LoadGraph(%s) = %v", name, err)
			continue
		}
		for _, n := range g.All() {
			if n.Kind == schema.KindAgent && n.Output == string(schema.ContractUI) {
				t.Errorf("%s: node %s is one agent that gives ygg.ui/v1; the UI design is an outline, recipes and a fanout over the screens", name, n.ID)
			}
		}
	}
	if graphs == 0 {
		t.Error("no folder holds a pack")
	}
}

// Spec §7.1: a person approves the product's screens from their prototypes before planning starts. The approval point
// stands between the UI design and its publication, which writes the choices made there into ui.md, and a rejection
// designs again.
func TestTheUIGateStandsBetweenTheUIDesignAndItsPublication(t *testing.T) {
	g := loadGraph(t)
	i := g.Index("ui-gate")
	if i < 0 {
		t.Fatal("the graph has no ui-gate node")
	}
	if n := g.Nodes[i]; n.Kind != schema.KindGate || n.Gate != gungnir.GateUI || n.Reruns != "ui-outline" {
		t.Errorf("ui-gate = %+v; want the ui approval point, which designs again from the outline on a rejection", n)
	}
	if i != g.Index("ui-design")+1 || i != g.Index("ui-docs")-1 || i > g.Index("plan") {
		t.Error("ui-gate comes right after ui-design and before ui-docs, ahead of the plan")
	}
}

// The acceptance check itself is defined by the leaf realm that has one (midgard-react), so the graph only names it.
func TestEveryTaskRunsTheLoopWithThreeReviewersThenTheGatesAndTheMoveWithAcceptance(t *testing.T) {
	g := loadGraph(t)
	body := taskBody(t, g)
	var ids []string
	for _, n := range body {
		ids = append(ids, n.ID)
	}
	if strings.Join(ids, ",") != "implement,feature-gate,merge-gate,land,pointer-gate,contract-gate,move" {
		t.Fatalf("the task shape = %v", ids)
	}
	impl := body[0]
	var rv []string
	for _, r := range impl.Reviewers {
		rv = append(rv, r.ID)
	}
	if impl.RealmFrom != schema.RealmLeaf || impl.Role != "implementer" || impl.Attempts != 3 || strings.Join(rv, ",") != "spec-compliance,simplicity,quality" {
		t.Errorf("implement = %+v; reviewers %v run in the spec's order (§9.5 rung 6)", impl, rv)
	}
	if !slices.Contains(impl.Reviewers[1].Skills, "ponytail-review") {
		t.Error("the simplicity reviewer does not load the Ponytail skill")
	}
	land, move := body[3], body[6]
	if land.BackTo != "implement" || move.BackTo != "implement" || !slices.Equal(move.Acceptance, []string{"accept"}) {
		t.Errorf("land %+v, move %+v: a refusal goes back to the implementer, and the move runs the acceptance check", land, move)
	}
}

func TestEveryPromptIsUsedAndEveryPromptTheGraphNamesIsThere(t *testing.T) {
	g := loadGraph(t)
	used := map[string]bool{}
	roles := map[string]bool{}
	exists := func(p string) error {
		_, err := os.Stat(filepath.Join(softwareDir, p))
		return err
	}
	for _, n := range g.All() {
		if n.Prompt != "" {
			used[filepath.Base(n.Prompt)] = true
			if err := exists(n.Prompt); err != nil {
				t.Errorf("node %s names the prompt %s: %v", n.ID, n.Prompt, err)
			}
		}
		if n.Role != "" {
			roles[n.Role] = true
		}
		for _, r := range n.Reviewers {
			used[filepath.Base(r.Prompt)] = true
			roles[r.Role] = true
			if err := exists(r.Prompt); err != nil {
				t.Errorf("reviewer %s names the prompt %s: %v", r.ID, r.Prompt, err)
			}
		}
	}
	for _, name := range names(t, filepath.Join(softwareDir, "prompts")) {
		if !used[name] {
			t.Errorf("prompts/%s is used by no node", name)
		}
	}
	for r := range roles {
		if !slices.Contains([]string{"planner", "designer", "implementer", "reviewer", "retrospective"}, r) {
			t.Errorf("the graph uses the role %q, which an operator's factory.yaml is not told to define", r)
		}
	}
}

// Spec §3.4: a move that changes a contract is the pointer-contract approval point. The gate judges the move
// that follows it, so it comes after the leaf has landed and before the move. The move also ships the routing
// indexes (spec §8): Odin builds REPOS.md's wiring block and .ygg/impact.json, and the shrink guard reads them.
func TestTheContractGateComesBeforeTheMoveAndTheMoveShipsTheRoutingIndexes(t *testing.T) {
	body := taskBody(t, loadGraph(t))
	by := map[string]int{}
	for i, n := range body {
		by[n.ID] = i
	}
	gate, move := body[by["contract-gate"]], body[by["move"]]
	if gate.Kind != schema.KindGate || gate.Gate != gungnir.GatePointerContract || by["contract-gate"] != by["move"]-1 || by["contract-gate"] < by["land"] {
		t.Errorf("contract-gate = %+v at %d; want the pointer-contract gate right before the move and after the land", gate, by["contract-gate"])
	}
	if !slices.Equal(move.Generated, []string{"REPOS.md", ".ygg/impact.json"}) {
		t.Errorf("the move generates %v; it must list both routing indexes so Odin builds them and the shrink guard reads them", move.Generated)
	}
	if loadPack(t).Routing != nil {
		t.Error("the pack sets a routing threshold; a project needs its bench first")
	}
}

// F2: the rehearsal's conformance reviewer ran out its 10-minute session on a review of about 62 KB, so the
// conformance session gets 20 minutes. The task loop's reviewers have 15 minutes (TL: up from 10, as the library's
// reviewers); no other deadline changes.
func TestConformanceHasTwentyMinutes(t *testing.T) {
	g := loadGraph(t)
	by := map[string]schema.Node{}
	for _, n := range g.All() {
		by[n.ID] = n
	}
	if got := time.Duration(by["conformance"].Timeout); got != 20*time.Minute {
		t.Errorf("conformance timeout = %v, want 20m (F2)", got)
	}
	body := taskBody(t, g)
	reviewers := 0
	for _, n := range body {
		for _, r := range n.Reviewers {
			reviewers++
			if got := time.Duration(r.Timeout); got != 15*time.Minute {
				t.Errorf("reviewer %s of %s timeout = %v, want 15m", r.ID, n.ID, got)
			}
		}
	}
	if reviewers != 3 {
		t.Errorf("the task loop has %d reviewers, want 3", reviewers)
	}
}

// The graph declares what every node takes and hands back (change typed-boundaries). ParseGraph runs CheckTypes, which
// refuses a join that does not type-check, a gate's re-run target that lacks rejection and a back_to target that lacks
// refusal; this test names the declarations too, so a change to one is a change to this list.
func TestTheGraphDeclaresEveryNodesTypes(t *testing.T) {
	g := loadGraph(t)
	if err := g.CheckTypes(); err != nil {
		t.Fatalf("CheckTypes() = %v", err)
	}
	want := map[string]struct {
		input  []string
		output string
	}{
		"design":          {[]string{"brief", "decisions", "rejection", "date", "resources"}, "ygg.design/v1"},
		"spec":            {[]string{"design", "decisions", "brief", "realm_rules", "rejection", "refusal", "date", "resources"}, "ygg.spec/v1"},
		"conformance":     {[]string{"spec", "design", "decisions", "resources"}, "ygg.conformance/v1"},
		"ui-outline":      {[]string{"spec", "design_input", "earlier_ui", "decisions", "rejection", "date", "resources"}, "ygg.ui-outline/v1"},
		"ui-recipes":      {[]string{"spec", "design_input", "earlier_ui", "ui-outline", "rejection", "resources"}, "ygg.ui-recipes/v1"},
		"ui-screen":       {[]string{"design_input", "ui-outline", "ui-recipes", "earlier_ui", "rejection", "date", "resources"}, "ygg.ui-screen/v1"},
		"plan":            {[]string{"spec", "design", "decisions", "ui-design", "realm_rules", "rejection", "refusal", "date", "resources"}, "ygg.plan/v1"},
		"reuse-review":    {[]string{"plan", "spec", "rejection", "resources"}, "ygg.reuse-review/v1"},
		"implement":       {[]string{"task", "ui-design", "api_contract", "open_findings", "check_results", "rejection", "refusal", "resources"}, "ygg.implement/v1"},
		"spec-compliance": {[]string{"task", "ui-design", "change", "open_findings", "check_results", "screens", "rejection", "resources"}, "ygg.review/v1"},
		"simplicity":      {[]string{"task", "change", "open_findings", "check_results", "rejection", "resources"}, "ygg.review/v1"},
		"quality":         {[]string{"task", "ui-design", "change", "open_findings", "check_results", "screens", "rejection", "resources"}, "ygg.review/v1"},
		"retro":           {[]string{"record", "resources"}, "ygg.retro/v1"},
	}
	type decl struct {
		input  []string
		output string
	}
	by := map[string]decl{}
	for _, n := range g.All() {
		by[n.ID] = decl{n.Input, n.Output}
		for _, r := range n.Reviewers {
			by[r.ID] = decl{r.Input, r.Output}
		}
	}
	for id, w := range want {
		n, ok := by[id]
		if !ok {
			t.Errorf("the graph has no node %s", id)
			continue
		}
		if !slices.Equal(n.input, w.input) || n.output != w.output {
			t.Errorf("%s declares input %v and output %q, want %v and %q", id, n.input, n.output, w.input, w.output)
		}
	}
	// A kind that declares neither is not an agent, a loop or a reviewer.
	for id, d := range by {
		if _, ok := want[id]; !ok && (len(d.input) > 0 || d.output != "") && id != "ui-design" {
			t.Errorf("%s declares input %v and output %q; it is not an agent, a loop or a reviewer", id, d.input, d.output)
		}
	}
	// The secret scan stops a publish and re-runs the node it publishes with a rejection (the founder's decision), and a
	// plan goes back to its planner with a refusal.
	// A fanout joins the answers of its body, so the body declares the rejection the secret scan's re-run carries.
	by["ui-design"] = decl{by["ui-screen"].input, by["ui-design"].output}
	if by["ui-design"].output != "ygg.ui/v1" {
		t.Errorf("ui-design outputs %q, want ygg.ui/v1", by["ui-design"].output)
	}
	for _, n := range g.All() {
		if n.Kind == schema.KindPublish && !slices.Contains(by[n.From].input, schema.SourceRejection) {
			t.Errorf("%s publishes %s, which does not declare rejection for the secret scan's re-run", n.ID, n.From)
		}
		if n.BackTo != "" && !slices.Contains(by[n.BackTo].input, schema.SourceRefusal) {
			t.Errorf("%s goes back to %s, which does not declare refusal", n.ID, n.BackTo)
		}
	}
	for _, n := range g.Nodes {
		if n.Kind == schema.KindTasks && n.From != "plan" {
			t.Errorf("the tasks node reads %q, want the plan node", n.From)
		}
	}
	if len(taskBody(t, g)) == 0 {
		t.Error("the graph has an empty task loop")
	}
}

// Change given-up-tasks (spec §4.2): the authors of the spec and of the plan are given the rules of the realms, so a
// requirement or a task agrees with the rules its builder has in the leaf. Gungnir gives the source to a scratch agent
// only.
func TestTheSpecAndThePlanAreGivenTheRealmsRules(t *testing.T) {
	g := loadGraph(t)
	found := map[string]bool{}
	for _, n := range g.All() {
		if n.ID != "spec" && n.ID != "plan" {
			continue
		}
		found[n.ID] = true
		if n.Kind != schema.KindAgent || !n.Scratch {
			t.Errorf("%s is not a scratch agent: no other node may declare %s", n.ID, schema.SourceRealmRules)
		}
		if !slices.Contains(n.Input, schema.SourceRealmRules) {
			t.Errorf("%s declares %v, without %s", n.ID, n.Input, schema.SourceRealmRules)
		}
	}
	for _, id := range []string{"spec", "plan"} {
		if !found[id] {
			t.Errorf("the graph has no node %s", id)
		}
	}
}

// The retrospective runs after the grade (change typed-boundaries §5): the record it reads exists only then. It is its own
// role, so the factory holds its model and CLI fixed across compared runs; it works in a scratch workspace (gungnir refuses read_only there) that
// holds the transcripts and the ledger copy, and it reads the skill `retro`.
func TestTheRetroComesAfterTheGrade(t *testing.T) {
	g := loadGraph(t)
	last := len(g.Nodes) - 1
	if last < 2 || g.Nodes[last-1].Kind != schema.KindGrade || g.Nodes[last-1].ID != "grade" || g.Nodes[last].ID != "retro" {
		t.Fatalf("the graph ends with %+v; want grade then retro", g.Nodes[max(0, last-1):])
	}
	if g.Nodes[last-2].Kind != schema.KindForeach {
		t.Errorf("the grade follows %+v; it follows the task loop, once every sandbox is done", g.Nodes[last-2])
	}
	n := g.Nodes[last]
	if n.Kind != schema.KindAgent || n.Role != "retrospective" || n.ReadOnly || !n.Scratch || n.Repo != "" ||
		n.Prompt != "prompts/retro.md" || !slices.Equal(n.Skills, []string{"retro"}) || !slices.Equal(n.Input, []string{"record", "resources"}) ||
		n.Output != "ygg.retro/v1" || n.MaxTurns != 40 || time.Duration(n.Timeout) != 30*time.Minute {
		t.Errorf("retro = %+v", n)
	}
	if err := g.CheckTypes(); err != nil {
		t.Errorf("CheckTypes() = %v", err)
	}
}

func TestEveryPromptNamesOnlyItsInputs(t *testing.T) {
	var graphs int
	for _, name := range names(t, ".") {
		if _, err := os.Stat(filepath.Join(name, "pack.yaml")); err != nil {
			continue
		}
		graphs++
		g, err := schema.LoadGraph(filepath.Join(name, "graph.yaml"))
		if err != nil {
			t.Errorf("LoadGraph(%s) = %v", name, err)
			continue
		}
		if err := g.CheckPrompts(name); err != nil {
			t.Errorf("%s: CheckPrompts() = %v", name, err)
		}
	}
	if graphs == 0 {
		t.Error("no folder holds a pack")
	}
}
