# Notes for coding agents

## Subsystem design and review

Before changing a documented subsystem, read its
[design reference](docs/subsystems/README.md) and verify the linked source.
When preparing or reviewing a PR, follow the same page's documentation update,
semantic change description, and review rules.

## Code standards

Write and review changes against the [code standards](docs/code-standards.md).

## Next builds and installation

For Next source updates, read the project skill
[`magpie-next-upstream-sync`](.agents/skills/magpie-next-upstream-sync/SKILL.md).
“只查版本” and “预演上游” are read-only. “同步上游”, “跟进官方”,
“处理上游冲突”, “接手更新” and “修复发包” select the relevant stage of
that workflow. Preserve the current official pin, resolve routine conflicts
from the three inputs and verify Next behavior. For a standalone bug, check
the pinned and newer upstream implementations before porting a fix.
Keep the last full baseline unchanged for a partial port. Repository
tracking runs in GitHub Actions. Local handoff starts on user request.
Before delivering a full upstream batch, replay both lists from the sync
audit. They cover UI tests added by Next and upstream tests changed here.
Check historical upstream deletions and newer screens even when an old
test merged without a textual conflict. A timed-out shard may retain
individual results. Keep it incomplete until a full run verifies its
inputs and every selected test file.

A successful preview can still say `manual review`. Check the pinned target
and any newer release separately. Finish and retire the pin before starting
the next batch. Run `python -I -B -X utf8 build/next-upstream.py audit` on
the committed candidate and check packaging impact against the last public
release. The [release runbook](docs/upstream-tracking.md) explains the
reviewed omissions and how to distinguish release checks from the full UI run.

For upstream maintenance and Windows release delivery, follow the
[Next release runbook](docs/upstream-tracking.md). Pin one batch, keep
Git history linear, validate locally on the current OS, and use GitHub
Actions for the release jobs and their platform checks.

## Repository ownership and cleanup

`origin` is our development and release repository,
`xue-ding-e/Magpie-Next`. Its permanent development branch is `main`.
`upstream` tracks `yetone/magpie` and supplies upstream changes for future
Next batches. Fetch upstream references and pin the reviewed commit before
bringing changes into Next. Keep Next's own features and fixes when updating
the upstream baseline.

Keep Git history linear. Never run `git merge`, use a pull that creates a
merge commit, or use GitHub's merge-commit action. Integrate reviewed work
with rebase, cherry-pick, or the runbook's single-parent upstream snapshot,
then use an ordinary fast-forward push. Recheck the remote tip before
publishing. Check local main as well. If another checkout delivered work to
local main during validation, preserve the approved commits in order,
replay the batch on that tip and validate the combined SHA on a new
candidate branch. A cleanup request does not authorize rewriting published history.

Keep temporary local branches, origin branches and worktrees only while
their work is needed. Before removing one, inspect its commits, staged and
unstaged changes, untracked files and needed ignored files. Check actual
content when work was rebased, ported or superseded on a newer upstream tree.
For unfinished work, find the chats using that checkout, ask their authors
to finish and commit, and wait for their handoff before removing it. Bring
useful work into Next, verify its replacement when superseded, then remove
the completed branches and worktrees. Close an obsolete PR after its work
has been delivered. The primary checkout and upstream's own branches stay
outside temporary-worktree and origin-branch cleanup.

Follow the user's validation and delivery scope for each batch. When the
user requests building and installing locally after a push without running
tests or waiting for CI, perform that delivery and report what was checked.
CI completion is required only when the requested outcome depends on it.

Every source build of this fork, including plain `go build`, uses this fork's
Next repository for updates. The distribution is defined unconditionally in
[`distribution_next.go`](internal/update/distribution_next.go), independently
of build tags, version labels and ambient feed variables. The [Makefile](Makefile)
and [package workflow](.github/workflows/next-windows-package.yml) retain their
explicit tags for packaging compatibility. After replacing a binary, verify
its source identity and own-repository updater; see the
[GUI shell update contract](docs/subsystems/gui-shell.md).
## Translations

Before adding or changing a string the user sees, read
[translating](docs/translating.md): where each language's words live,
what checks them, and the Korean glossary.

## Community PRs

Before reviewing a community PR, read [contributors](docs/contributors.md):
what stops a review for possible harm, what is closed unreviewed, and the
authors whose PRs are closed on sight.

## Lessons

Before changing code, read [LESSONS.md](LESSONS.md): what recent merged
work got wrong and the rule that would have caught it.

## Built-in subscriptions that a plugin serves

These built-in subscriptions are retired. Reaching them can break their
vendors' terms, so they moved out of magpie into community OpenCode plugins,
which keeps magpie itself from being banned. Each one has a plugin that does
the same job:

| Subscription | id | Plugin (npm) | Mover |
| --- | --- | --- | --- |
| Antigravity | `antigravity` | `@magpie-community/opencode-antigravity-auth` | `internal/provider/migrate_antigravity.go` |
| Command Code | `commandcode-plan` | `@magpie-community/opencode-commandcode-auth` | `internal/provider/migrate_side.go` |
| Cursor | `cursor` | `@magpie-community/opencode-cursor-auth` | `internal/provider/migrate_side.go` |
| Devin | `devin` | `@magpie-community/opencode-devin-auth` | `internal/provider/migrate_side.go` |
| Factory | `factory` | `@magpie-community/opencode-factory-auth` | `internal/provider/migrate_factory.go` |
| Grok | `grok` | `@magpie-community/opencode-grok-auth` | `internal/provider/migrate_side.go` |
| Kiro | `kiro` | `@magpie-community/opencode-kiro-auth` | `internal/provider/migrate_kiro.go` |
| Xiaomi MiMo | `mimo-app` | `@magpie-community/opencode-mimo-auth` | `internal/provider/migrate_mimo.go` |
| Qoder, Qoder CN | `qoder`, `qoder-cn` | `@magpie-community/opencode-qoder-auth` | `internal/provider/migrate_qoder.go` |
| WorkBuddy, WorkBuddy AI | `workbuddy`, `workbuddy-ai` | `@magpie-community/opencode-workbuddy-auth` | `internal/provider/migrate_workbuddy.go` |
| ZCode | `zcode` | `@magpie-community/opencode-zcode-auth` | `internal/provider/migrate_zcode.go` |
| Zed | `zed` | `@magpie-community/opencode-zed-auth` | `internal/provider/migrate_zed.go` |

The `movers` map in `internal/provider/migrate*.go` is the source of truth.
`TestMovedBuiltinsSayTheirPlugin` fails when a mover has no notice in its
code.

### Which code actually runs

Two cases decide it:

- **Moved:** the user moved the subscription onto its plugin, from the
  editor's "Move to plugin" (or `provider.Adopt`). Its `migrations.json`
  state is `plugin` (`provider.Moved(id)`). A new user never sees a
  deprecated built-in: the Add sheet leaves one with no account out
  (`unusedSub` in app.js), so it is installed from the Plugins page. A user
  who installs the plugin themselves is moved too
  (`provider.HandOver`): at once when the built-in has no accounts, from the
  gateway's hourly loop (`KeepRetiringMoved`) when it has, unless the
  plugin is signed in under its own `-plugin` id already. Until
  then the Add sheet shows the plugin's tile only (`replacedSub` in app.js).
  Since 10-16 the built-ins are being retired: the hourly loop's
  `MoveRetiring` moves every subscription with a mover that still has
  built-in accounts, a user who moved back included, and there is no way
  back. Turning the plugin off turns the subscription off with it; removing
  it records `removed` (accounts kept with the plugin's sign-ins), and
  installing it again gives the subscription back.
- **Not moved:** the user still has accounts from the built-in: the move
  hasn't run yet, or it failed (tried again after six hours). Nothing
  serves them until it runs.
- **Retired:** the built-in's code is gone (`retiredBuiltins` in
  `internal/provider/migrate.go`; `provider.BuiltinRetired(id)`). The
  plugin serves it, moved or not. Accounts not moved yet are served by
  nothing; a line over the Providers list says so, with why and a Move
  (`providers.unmoved`, `unmovedLine` in app.js). With no row of its own,
  the Add sheet leaves it to the Plugins page (`unusedSub`). Every
  subscription in the table above is retired (10-17; Antigravity 11-15);
  gates ask `provider.PluginServes(id)` (moved or retired). Gemini CLI
  (`gemini`) and the agy agent stay built in.
- **Antigravity's plugin is withdrawn for anyone new** (the owner, 11-15:
  正在使用的继续正常，加个提示，新用户不让下载): Google bans accounts it
  sees on Code Assist through Antigravity's own client. The built-in's code
  is still in the tree, but `googleLogins` lists nothing once the plugin
  serves it, so it asks Google for nothing; the mover reads
  `googleSavedLogins`. The plugin (0.2.1, the mover's min) serves as
  before for whoever has it, and the Providers page tells them the risk
  and points to Antigravity (agy TUI),
  `@magpie-community/opencode-agy-tui-auth`, the only plugin magpie
  suggests for Antigravity (the owner, 12-11; `withdrawn` in
  `/api/providers`). Antigravity (local agy CLI),
  `@magpie-community/opencode-agy-cli-auth`, isn't on npm: it is held
  back (`plugin.HeldBack`), so Discover lists it and Add installs it only
  for a user who has it listed, and the withdrawn plugin's accounts move
  into an agy-cli the user has, never one installed for the move
  (`provider.MoveToAgy`). `internal/plugin/testdata/npm_published.txt`
  lists the packages npm has, and the guard tests fail on a package
  magpie names that isn't there. `plugin.Add` turns it away
  for anyone who doesn't have it listed (`plugin.RefuseWithdrawn`); the
  mover installs it for the user's own accounts under
  `plugin.KeepWithdrawn`, and it left the registry. Don't offer it to
  anyone new. The built-in route's tests serve it again through
  `provider.AntigravityBuiltinForTest()` until its code is taken out
  (#6723).

The plugin does everything: sign-in, refresh, models, requests, usage and
errors. It runs in the plugin host (`internal/plugin`). The built-ins'
sign-in, models, usage and gateway translators are gone. What is left of
them in `internal/provider` (and `internal/qoder/endpoints.go`) reads the
built-in's saved accounts so the mover can carry them over. The gateway
sends every request to the plugin's fetch.

So a bug report about one of these subscriptions is usually about the
plugin:

1. Check whether the user's subscription is moved. A moved provider's row in
   `/api/providers` has `move.state == "plugin"`; the provider id is in
   `onPlugins`.
2. Fix the plugin in the community repo,
   [magpie-community/plugins](https://github.com/magpie-community/plugins)
   (`packages/<name>`, provider id = the built-in's id; checked out locally
   at `~/workspace/projects/magpie-commuity-plugins`). Publish a new version.
3. Raise the mover's `min` to that version. `keepMovedCurrent` then updates
   every moved user's plugin. Replace the comment beside `min` with what
   that version brings; don't prepend to the old one.

This magpie-side code still runs for moved subscriptions:

- the plugin host: `internal/plugin`, `host.js`;
- `internal/provider/plugins.go`, `plugin_usage.go` (`movedCards`) and
  `pluginsignin.go`;
- the move itself: `internal/provider/migrate*.go`;
- the GUI's plugin paths in `internal/gui/assets/app.js`: `subOf`,
  `pluginSubs` and `startPluginSignIn`.

The parity tests, `internal/gateway/plugin_*_test.go`, hold each plugin to
what its built-in did.
