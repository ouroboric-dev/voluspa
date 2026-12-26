---
title: Voluspa architecture
status: draft
date: 2026-10-19
related: [https://github.com/ouroboric-dev/yggdrasil/blob/main/docs/2-engineering/specs/2026-10-11-yggdrasil-v0-spec.md]
style: reference
---

# Voluspa architecture

The graph library: one folder per graph, with its stage prompts.

## Responsibilities

- Holds the graphs Odin runs, one folder per graph, as graph packs. A graph pack holds a `pack.yaml`, a
  `graph.yaml` and the `prompts/` the graph names, and no recipe (no checks, leaf, sandbox or services).
- Holds `software`, 0.1.0: the graph of a software product (spec §4.2) and the prompts of its planning stages and
  its three reviewers. It moved here from `midgard-react` with its prompts byte for byte.
- Holds `software-checks-once`, 0.1.0, in `graphs/` (change checks-run-once, backlog B-380): a copy of the library
  graph `voluspa/software` whose `land` and `move` say `recheck: changed`. Land does not run the leaf's checks again
  on the commit the task loop checked, with the same inputs; the move does not run them again on the commit land
  landed, and always runs the acceptance check. `software` keeps `always`, so the two can be run on the same brief
  and compared. Its header names the Voluspa commit it was copied from. `checks_once_test.go` fails when it differs
  from `software` in anything but its header, its name and those two lines.
- Holds `software-scenarios`, 0.1.0, in `graphs/` (change binding-contract-and-scenarios, backlog B-336): a copy of
  the library graph `voluspa/software` with a binding API contract and scenarios. The step `contract` follows the
  spec's publication, and `contract-docs` publishes it to `docs/contract/openapi.yaml`. After the UI design, the step
  `scenarios` runs as the node `write-scenarios`, since `scenarios` is the name of the loop's built-in source;
  `scenarios-docs` publishes its feature files to `docs/scenarios/`, and the approval point `scenarios`
  (`scenarios-gate`) shows them beside the contract. The node `plan` uses the step `plan-bound`, with its input
  `feature-scenarios` bound to `write-scenarios`, so each task names the scenarios it unblocks; the tasks loop uses
  `implement-scenarios`, and the move's acceptance is `[accept, scenarios]`. The graph parameter `scenarios-timeout`
  (15m) sets `tasks.implement.scenarios-timeout`, the scenarios rung's time limit; `contract-*` and
  `write-scenarios-*` set the new steps' turns and time limits. Its header names the Voluspa commit it was copied from.
  `software_scenarios_test.go` fails when it differs from `software` in anything else, and resolves it with
  Jormungandr's steps and loops.
- Holds `change`, 0.1.0, in `graphs/` (change 2026-12-12-change-graph, spec §3.1): the graph that plans and builds a
  change to an existing project, `serves: [midgard-react, helheim-go, nidavellir-go]` (change
  2026-12-25-changes-across-repositories, T001). A run that changes a website is started with `--design`, the design
  input of that website: the realm's check `tokens` compares the two, and the graph itself takes no design input. It
  has no UI design either, so no task lists a screen and nothing is photographed. A proposal, a delta spec and a plan,
  each gated and published into the project's change folder (`layout: change`), then the tasks loop (the loop `implement` with
  `ui-design` unbound, `land` and `move` with `recheck: changed`, no `generated`), the grade and the retro. Its steps
  are Jormungandr's (`proposal`, `change-spec`, `change-plan`, and the reused `conformance`, `reuse-review`, `retro`).
  It changes no other graph. `TestTheChangeGraphResolves` checks its nodes, binds, layouts and parameters.
- Holds `change-small`, 0.1.0, in `graphs/`: the `change` graph for a small change, the kind a proposal can say whole. It
  drops `spec`, `conformance`, `spec-gate`, `spec-docs` and `reuse-review`, and their parameters, and `plan` is
  `change-plan` with `spec` unbound, so the plan is written from the proposal alone (its success criteria are the
  requirements, the project's leaves the only layers). Every other node is `change`'s, node for node, so the per-task
  reviewers, the checks and the guardrail stop are the same. The operator chooses the graph (`ygg run --graph
  voluspa/change-small`); nothing routes a change. `TestTheChangeSmallGraphIsTheChangeGraphWithoutTheSpecStages`
  checks it against `change`.
- Holds `redesign`, 0.1.0, in `graphs/` (change 2026-12-23-redesign-graph, backlog B-551): it rebuilds the screens of
  an existing product, `serves: [midgard-react, helheim-go, nidavellir-go]`, with a design input. A proposal from the
  brief and the project, a full spec of the product as it will be (`redesign-spec`), its conformance against the
  proposal (`redesign-conformance`) and, after the UI design, a plan that changes the existing code (`redesign-plan`).
  Every other node from the spec's publication on is `software`'s; `redesign_test.go` checks that. `init` keeps the
  leaves the project has, creates no repository and copies the design input into the web leaf.
- Creates repositories only in the graphs that build new software: `software`, `software-checks-once`,
  `software-scenarios`, `software-web` and the legacy pack `software/` have `creates: true` on their `init` node. A graph
  without it creates none, and Odin refuses a spec that names a repository the project lacks. `newrepos_test.go` checks it.
- Lets a plan have several repositories in `change` alone: its node `ready` has `parts: true`, so each repository is a
  part, which is merged on its own, and the run waits for a merge that a later part needs. The same test file checks it.
- Holds `software-web`, 0.1.0, in `graphs/` (change 2026-12-23-web-only-product, backlog B-592): `software` for a
  product that is only a web app, `serves: [midgard-react]`. The node `spec` uses the step `web-spec`, which names one
  leaf that consumes nothing, so the leaf is standalone: no API, no database and no store. It needs a design input.
  Every other node and every parameter is `software`'s, and `software_web_test.go` fails when they differ.
- The nodes `spec` and `plan` declare `realm_rules` (change given-up-tasks, spec §4.2 and §9.4): Odin gives their
  authors each realm's rules file, the `AGENTS.md` its leaves hold. Their prompts say that a requirement or a task
  never says otherwise than a rule of its leaf's realm and repeats none, and that an author who needs otherwise
  answers `blocked`. So the two prompts hold only the facts of the runtime that no rules file holds. The
  spec-compliance reviewer judges a task that disagrees with the leaf's `AGENTS.md` by `AGENTS.md`, and notes it.
- The UI design (change ui-design-per-screen) runs after the spec only when the spec names a leaf of a UI realm
  (`when: ui-realm`), in three stages. `ui-outline`, a scratch planner, reads the spec, the owner's decisions, the
  run's design input and the product's earlier UI designs (`earlier_ui`, change screen-model; the only nodes that
  declare it) and returns `ygg.ui-outline/v1`: the screens, their addresses and flows, and the components they use.
  `ui-recipes`, another planner, returns `ygg.ui-recipes/v1`: one recipe for each component. `ui-design`, a
  `fanout` node, then runs its body `ui-screen` once for each screen of the outline, in the role `designer` (so
  the screens' reasoning is set in `factory.yaml` apart from the planner's), and each answer is `ygg.ui-screen/v1`.
  Odin joins the answers into `ygg.ui/v1` and checks the whole.
- The two prompts of the screens say what the change ui-design-quality asks (spec §4.2 and §9.4). `ui-outline.md`
  asks for each screen's brief (`first_read`, `primary_action`, `density`), for the kind of each state (`failure`,
  which the spec names, or `empty`, `error` and `step`, which are moments of the design only), and for the shells:
  each a name, a header and a footer as markup, which Odin writes around every screen that names the shell. It shows
  one shell and one screen. `ui-screen.md` asks for one `main` in the page frame `ds-page`, with no header, footer
  or navigation, and for one moment on a page: every other moment is a state of the outline with its own prototype,
  and the prompt no longer asks for a section below. It names the layout classes (`ds-page`, `ds-stack`, `ds-row`,
  `ds-grid`, `data-gap`, `data-width`) and holds the design rules: the brief's first read first, one button of the
  company's variant and the others `outlined`, a link beside a button in a row or a stack, the word budgets, a narrow
  page of fields, and an error message that says what to do. Each of the three prompts of the stage stays within 8 KB.
  `plan.md` says that the planner is given the failure states only. The shipped graph sets `parallel: 1`: one screen at
  a time. Each stage sets `max_tokens` and `max_turns`; for the screens they are the limits of one session.
  `ui-docs` publishes `ui.md` and one prototype page for each screen, and the planner reads them. Between the two
  is the `ui` approval point (`ui-gate`): it stops in every mode, a person reviews the prototypes with
  `ygg run review`, and what they choose there is written into `ui.md`. A rejection designs again from `ui-outline`,
  and a run that skipped the UI design skips the gate.
- In each task, the implementer and the spec-compliance and quality reviewers declare `ui-design` too: in a leaf
  of a UI realm Odin gives them `ui.md` and the prototypes there for the session. The reviewers compare each screen
  of the task with its prototype from the code: no screenshot of a built screen is captured yet.
- The `spec` prompt asks the contract to send rules such as `canDownload`; the `plan` prompt makes no task only to
  build a component Odin lists as unchanged from an earlier design; the quality reviewer checks a leaf that holds
  `screen-model.md` against its section "For reviewers" (change screen-model).
- `software` declares `design_input: true`: a run of it takes `ygg run --design DIR`, and is refused without one.
- A run names its graph with `--graph`; a project pins it in `umbrella.yaml`. A leaf's implementer prompt,
  template, stack and checks stay in the leaf's realm.
- Its files are MIT-licensed (`software/`).

## Depends on

- Gungnir's schemas: the pack and the graph (each graph in `graphs/` holds `schema: 3`; the legacy pack's
  `software/graph.yaml` holds `schema: 2`), and its `process` package, which the tests resolve the library graphs
  with.
- Jormungandr, in `go.mod` for the tests only (Go has no test-only scope): the steps and loops the graphs use, read
  from the module `go.mod` pins, or from the `go.work` copy when one is used. Under the Yggdrasil umbrella's
  `go.work`, the tests that resolve need its `engine/jormungandr` at the pinned commit or later.
- Havamal's `ponytail-review` skill, for the reuse review and the simplicity reviewer.
- The operator's `factory.yaml` defines the roles `planner`, `implementer` and `reviewer` the graph names.

## Tests

`go test ./...` checks each graph pack, its graph and its prompts against Gungnir's schemas. It resolves `software`,
`software-checks-once`, `software-scenarios`, `software-web` and `change` as `ygg run --graph` does, with the Jormungandr `go.mod`
pins (or the `go.work` copy when one is used), and pins the bytes and the flat graph of each graph that was there
before `software-scenarios`. Each copy of `software` names in its header a Voluspa commit whose `software` is the
pinned bytes; that test reads the history, so it skips in a shallow clone. The examples of the
UI prompts are read by Gungnir's own checks (`CheckPrototype`, `CheckShell` and the contracts), with the layout
classes and a button variant as a design input gives them, and the numbers the prompts name are Gungnir's
constants.

## CI

`.github/workflows/ci.yml` has one job, `test`, the required check on `main`. It runs in the Go image of
the devcontainer, without `go.work`, and runs `gofmt`, `go vet`, `go test -race` as a non-root user, and
`govulncheck`. The pr-bot cannot change the workflow; the founder pushes changes to it.

## Source

The v0 engineering spec. When this page and the spec differ, the spec wins.
