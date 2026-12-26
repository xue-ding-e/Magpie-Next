"""Exercise two independent Git histories against local remotes and a fake Actions API."""
import contextlib
import importlib.util
import io
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch


spec = importlib.util.spec_from_file_location("upstream_sync", Path(__file__).with_name("next-upstream.py"))
sync = importlib.util.module_from_spec(spec)
spec.loader.exec_module(sync)


def git(repo, *args):
    return subprocess.check_output(["git", "-C", str(repo), *args], text=True).strip()


def put(repo, name, value):
    path = repo / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(value, encoding="utf-8", newline="\n")


def save(repo, message):
    git(repo, "add", "-A")
    git(repo, "commit", "-q", "-m", message)
    return git(repo, "rev-parse", "HEAD")


class SyncTests(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.up = self.root / "official"
        self.dev = self.root / "next"
        self.origin = self.root / "origin.git"
        for repo in (self.up, self.dev, self.origin):
            repo.mkdir()
        environment = {k: v for k, v in os.environ.items() if not k.startswith(("GH_", "GITHUB_", "GIT_"))}
        environment.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1", GIT_TERMINAL_PROMPT="0",
                           GIT_ALLOW_PROTOCOL="file", HOME=str(self.root), USERPROFILE=str(self.root),
                           GIT_AUTHOR_NAME="Test", GIT_AUTHOR_EMAIL="test@example.invalid",
                           GIT_COMMITTER_NAME="Test", GIT_COMMITTER_EMAIL="test@example.invalid",
                           GITHUB_REPOSITORY=sync.NEXT, GITHUB_REF="refs/heads/main",
                           GITHUB_EVENT_PATH=str(self.root / "event.json"))
        self.enterContext(patch.dict(os.environ, environment, clear=True))
        git(self.origin, "init", "--bare", "--template=", "-q", "-b", "main")
        for repo in (self.up, self.dev):
            git(repo, "init", "--template=", "-q", "-b", "main")
            put(repo, "main.go", "package main\n")
            put(repo, "internal/gui/tests/first.test.cjs", "// fixture\n")
        original = save(self.up, "Official baseline")
        git(self.up, "tag", "v0.1.1")
        base = dict(tag="v0.1.1", commit=original, tree=git(self.up, "rev-parse", "HEAD^{tree}"), ui_tests=1)
        put(self.dev, sync.STATE, json.dumps(base, indent=2) + "\n")
        put(self.dev, "internal/fork/next.go", "package fork\n")
        self.initial = save(self.dev, "Independent Next history")
        self.release = "next-" + self.initial[:12]
        git(self.dev, "tag", self.release)
        git(self.dev, "remote", "add", "origin", str(self.origin))
        git(self.dev, "push", "-q", "origin", "main", self.release)
        self.enterContext(contextlib.chdir(self.dev))
        self.enterContext(patch.object(sync, "UPSTREAM", str(self.up)))
        self.enterContext(patch.object(sync, "gh", self.gh))
        self.runs = []
        self.fail_dispatch = None
        self.lost_reply = None
        self.run_fields = {}
        self.artifacts = True
        self.expired_runs = set()

    def gh(self, *args):
        if args[:2] == ("run", "list"):
            workflow = args[args.index("--workflow") + 1]
            return json.dumps([r for r in reversed(self.runs) if r["workflow"] == workflow])
        if args[:2] == ("workflow", "run"):
            workflow, branch = args[2], args[args.index("--ref") + 1]
            if workflow == self.fail_dispatch:
                raise RuntimeError("interrupted dispatch")
            sha = git(self.origin, "rev-parse", "refs/heads/" + branch)
            label = "publish" if "publish=true" in args else "validate"
            number = len(self.runs) + 1
            sequence = 1 + sum(r["workflow"] == workflow for r in self.runs)
            self.runs.append(dict(workflow=workflow, databaseId=number, number=sequence, headBranch=branch, headSha=sha,
                                  displayTitle=f"Next Windows {label} {sha}", url=f"fixture/{number}",
                                  event="workflow_dispatch", status="queued", conclusion=""))
            if workflow == self.lost_reply:
                raise RuntimeError("dispatch receipt lost")
            return f"fixture/{number}"
        if args[0] == "api":
            path = args[1]
            if path == f"repos/{sync.NEXT}/releases/latest":
                return self.release
            if path == f"repos/{sync.NEXT}/actions/workflows/{sync.PACKAGE}":
                return json.dumps(dict(id=17, path=".github/workflows/" + sync.PACKAGE))
            prefix = f"repos/{sync.NEXT}/actions/runs/"
            if path.startswith(prefix):
                run_id, _, suffix = path[len(prefix):].partition("/")
                row = self.runs[int(run_id) - 1]
                if suffix == "artifacts":
                    artifact = dict(name="magpie-next-windows-" + row["headSha"], expired=int(run_id) in self.expired_runs)
                    return json.dumps(dict(artifacts=[artifact] if self.artifacts else []))
                result = dict(id=int(run_id), run_number=row["number"], workflow_id=17, path=".github/workflows/" + row["workflow"],
                              event=row["event"], head_sha=row["headSha"], head_branch=row["headBranch"],
                              repository=dict(full_name=sync.NEXT), head_repository=dict(full_name=sync.NEXT),
                              status=row["status"], conclusion=row["conclusion"], display_title=row["displayTitle"])
                return json.dumps(result | self.run_fields)
        raise AssertionError(args)

    def official(self, number, path="internal/feature/new.go"):
        put(self.up, path, f"// official change {number}\n")
        commit = save(self.up, "Official change")
        git(self.up, "tag", f"v0.1.{number}")
        return commit

    def checked_main(self):
        git(self.dev, "fetch", "-q", "--no-tags", "origin", "refs/heads/main")
        git(self.dev, "switch", "-q", "--detach", "FETCH_HEAD")

    def invoke(self, mode, tag=""):
        out = io.StringIO()
        with patch.object(sys, "argv", ["sync", mode, "--tag", tag]), contextlib.redirect_stdout(out):
            sync.run()
        return out.getvalue()

    def pass_run(self, row):
        row.update(status="completed", conclusion="success")
        run = json.loads(self.gh("api", f"repos/{sync.NEXT}/actions/runs/{row['databaseId']}"))
        put(self.root, "event.json", json.dumps(dict(action="completed", repository=dict(full_name=sync.NEXT),
                                                     workflow_run=run)))

    def test_two_batches_stale_validation_and_partial_dispatch(self):
        second = self.official(2)
        self.assertIn("clean candidate", self.invoke("preview"))
        self.assertFalse(sync.refs("origin", "refs/heads/sync/*"))
        self.invoke("integrate")
        self.invoke("integrate")
        self.assertEqual(len(self.runs), 1)
        self.pass_run(self.runs[0])
        put(self.dev, "internal/fork/extra.go", "// concurrent Next change\n")
        newer = save(self.dev, "Concurrent work")
        git(self.dev, "push", "-q", "origin", "HEAD:main")
        self.assertIn("superseded", self.invoke("finish"))
        self.assertEqual(git(self.origin, "rev-parse", "main"), newer)
        self.invoke("integrate")
        self.pass_run(self.runs[1])
        self.artifacts = False
        with self.assertRaisesRegex(ValueError, "artifact"):
            self.invoke("finish")
        self.assertEqual(git(self.origin, "rev-parse", "main"), newer)
        self.artifacts = True
        self.fail_dispatch = "test-ui.yml"
        with self.assertRaisesRegex(RuntimeError, "interrupted"):
            self.invoke("finish")
        self.checked_main()
        promoted = git(self.dev, "rev-parse", "HEAD")
        self.assertEqual(promoted, self.runs[1]["headSha"])
        self.assertEqual(git(self.dev, "rev-parse", "HEAD^"), newer)
        self.assertTrue(sync.refs("origin", sync.PINS + "*"))
        # Publishing may finish while the recovery of the other dispatches waits.
        self.release = "next-" + promoted[:12]
        git(self.dev, "push", "-q", "origin", promoted + ":refs/tags/" + self.release)
        self.runs[2].update(status="completed", conclusion="success")
        self.runs[3].update(status="completed", conclusion="failure")
        self.fail_dispatch = None
        self.invoke("integrate")
        self.assertEqual(sorted(r["workflow"] for r in self.runs if r["headBranch"] == "main"),
                         sorted([sync.PACKAGE, "test.yml", "test-ui.yml", "upstream-alignment.yml"]))
        self.assertEqual(git(self.dev, "show", "HEAD:internal/fork/extra.go"), "// concurrent Next change")
        self.assertEqual(json.loads((self.dev / sync.STATE).read_text())["commit"], second)
        self.assertFalse(sync.refs("origin", "refs/heads/sync/*"))
        third = self.official(3, "internal/gui/tests/second.test.cjs")
        self.invoke("integrate")
        self.pass_run(self.runs[-1])
        self.invoke("finish")
        self.checked_main()
        state = json.loads((self.dev / sync.STATE).read_text())
        self.assertEqual((state["commit"], state["ui_tests"]), (third, 2))
        self.assertEqual(git(self.dev, "rev-parse", "HEAD^"), promoted)
        self.assertIn("current", self.invoke("preview"))
        self.assertFalse(sync.refs("origin", "refs/heads/sync/*"))

    def test_conflict_holds_first_tag_and_main(self):
        put(self.dev, "main.go", "// maintained locally\n")
        main = save(self.dev, "Next edit")
        git(self.dev, "push", "-q", "origin", "main")
        second = self.official(2, "main.go")
        self.assertIn("main.go", self.invoke("preview"))
        with self.assertRaises(SystemExit):
            self.invoke("integrate")
        self.official(3)
        self.assertIn(second, self.invoke("preview"))
        with self.assertRaisesRegex(ValueError, "Pending batch"):
            self.invoke("integrate", "v0.1.3")
        self.assertEqual(git(self.origin, "rev-parse", "main"), main)
        self.assertEqual(self.runs, [])

    def test_preview_shows_conflicts_controls_and_newer_tag_without_moving_pin(self):
        put(self.dev, "main.go", "// Next version\n")
        parent = save(self.dev, "Next edit")
        git(self.dev, "push", "-q", "origin", "main")
        put(self.up, "build/changed.sh", "# reviewed separately\n")
        commit = self.official(2, "main.go")
        with self.assertRaises(SystemExit):
            self.invoke("integrate")
        self.official(3)
        with patch.dict(os.environ, GITHUB_ACTIONS="true"):
            preview = self.invoke("preview")
        self.assertIn("::warning", preview)
        self.assertIn("main.go", preview)
        self.assertIn("build/changed.sh", preview)
        self.assertIn("v0.1.3", preview)
        self.assertIn("v0.1.2", preview)
        self.assertEqual(sync.refs("origin", "refs/heads/sync/*"), {sync.PINS + "v0.1.2-" + commit: parent})
        self.assertFalse(self.runs)

    def test_audit_verifies_committed_identity_inventory_and_missing_paths(self):
        target = self.official(2)
        git(self.up, "tag", "-a", "v0.1.3", "-m", "Annotated release")
        state = sync.resolve_tag("v0.1.3")
        self.assertEqual(state["commit"], target)
        self.assertNotEqual(git(self.up, "rev-parse", "v0.1.3"), target)
        put(self.dev, sync.STATE, json.dumps(dict(state, ui_tests=2)) + "\n")
        save(self.dev, "Incorrect inventory")
        with self.assertRaisesRegex(ValueError, "inventory"):
            self.invoke("audit")
        put(self.dev, sync.STATE, json.dumps(dict(state, ui_tests=1)) + "\n")
        save(self.dev, "Missing the source")
        with self.assertRaisesRegex(ValueError, "internal/feature/new.go"):
            self.invoke("audit")
        put(self.dev, "internal/feature/new.go", "// official change 2\n")
        save(self.dev, "Include the source")
        self.assertIn("audited", self.invoke("audit"))
        with self.assertRaisesRegex(ValueError, "tag"):
            self.invoke("audit", "v0.1.2")
        self.assertEqual(git(self.origin, "rev-parse", "main"), self.initial)
        self.assertFalse(self.runs)

    def test_audit_lists_only_extra_ui_fixtures_even_when_sources_match(self):
        state = json.loads(git(self.dev, "show", "HEAD:" + sync.STATE))
        put(self.dev, "internal/gui/tests/legacy.test.cjs", "// fixture\n")
        put(self.dev, "internal/gui/tests/helper.cjs", "// helper\n")
        put(self.dev, sync.STATE, json.dumps(dict(state, ui_tests=2)) + "\n")
        save(self.dev, "Retain a historical test alongside a helper")
        output = self.invoke("audit")
        self.assertIn('Next-only UI tests (1): ["internal/gui/tests/legacy.test.cjs"]', output)
        self.assertNotIn("first.test.cjs", output)
        self.assertNotIn("helper.cjs", output)
        self.assertFalse(self.runs)

    def test_audit_separates_changed_official_tests_from_next_only_files(self):
        state = json.loads(git(self.dev, "show", "HEAD:" + sync.STATE))
        put(self.dev, "internal/gui/tests/first.test.cjs", "// changed by Next\n")
        put(self.dev, "internal/gui/tests/added.test.cjs", "// new in Next\n")
        put(self.dev, "internal/gui/tests/extra.cjs", "// helper\n")
        put(self.dev, sync.STATE, json.dumps(dict(state, ui_tests=2)) + "\n")
        save(self.dev, "Change a shared test alongside a new one")
        output = self.invoke("audit")
        self.assertIn('Next-only UI tests (1): ["internal/gui/tests/added.test.cjs"]', output)
        self.assertIn('Next-modified UI tests (1): ["internal/gui/tests/first.test.cjs"]', output)
        self.assertNotIn("extra.cjs", output)
        self.assertFalse(self.runs)

    def test_release_controls_require_review(self):
        self.official(2, ".github/workflows/synthetic.yml")
        self.assertIn("controls need review", self.invoke("preview"))
        with self.assertRaises(SystemExit):
            self.invoke("integrate")
        self.assertFalse(sync.refs("origin", sync.CANDIDATES + "*"))
        self.assertEqual(git(self.origin, "rev-parse", "main"), self.initial)

    def test_project_instructions_require_review(self):
        for n, path in enumerate(("AGENTS.md", ".agents/skills/magpie-next-upstream-sync/SKILL.md"), 2):
            with self.subTest(path=path):
                self.official(n, path)
                self.assertIn(path, self.invoke("preview"))
        self.assertFalse(sync.refs("origin", sync.PINS + "*"))
        self.assertEqual(git(self.origin, "rev-parse", "main"), self.initial)

    def test_prepare_recovers_pinned_conflict_and_keeps_resolution_next_time(self):
        put(self.dev, "main.go", "// Next owns this line\n")
        parent = save(self.dev, "Next change")
        git(self.dev, "push", "-q", "origin", "main")
        put(self.up, "side.go", "// alongside the conflict\n")
        second = self.official(2, "main.go")
        with self.assertRaises(SystemExit):
            self.invoke("integrate")
        third = self.official(3, "later.go")
        with self.assertRaisesRegex(ValueError, "linked worktree"):
            self.invoke("prepare")
        folder = self.root / "review"
        git(self.dev, "worktree", "add", "--detach", "-q", str(folder), parent)
        with contextlib.chdir(folder):
            put(folder, "untracked", "keep")
            with self.assertRaisesRegex(ValueError, "clean"):
                self.invoke("prepare")
            self.assertEqual((folder / "untracked").read_text(), "keep")
            (folder / "untracked").unlink()
            self.assertIn(second, self.invoke("prepare"))
            self.assertIn("<<<<<<<", (folder / "main.go").read_text())
            self.assertEqual(git(folder, "show", ":1:main.go"), "package main")
            self.assertEqual(git(folder, "show", ":2:main.go"), "// Next owns this line")
            self.assertEqual(git(folder, "show", ":3:main.go"), "// official change 2")
            self.assertEqual(git(folder, "show", ":side.go"), "// alongside the conflict")
            self.assertFalse((folder / "later.go").exists())
            self.assertEqual(git(folder, "show", ":" + sync.STATE), git(folder, "show", "HEAD:" + sync.STATE))
            self.assertEqual(git(self.origin, "rev-parse", "main"), parent)
            self.assertFalse(self.runs)
            put(folder, "main.go", "// keep both changes\n")
            with self.assertRaisesRegex(ValueError, "clean"):
                self.invoke("prepare")
            self.assertEqual((folder / "main.go").read_text(), "// keep both changes\n")
            target = sync.resolve_tag("v0.1.2")
            put(folder, sync.STATE, json.dumps(dict(target, ui_tests=1)) + "\n")
            resolved = save(folder, "Review and record the second release")
            tree, issues = sync.candidate_tree(resolved, second, sync.resolve_tag("v0.1.3"))
            self.assertEqual(issues, [])
            self.assertEqual(git(folder, "show", tree + ":main.go"), "// keep both changes")
            self.assertEqual(git(folder, "show", tree + ":later.go"), "// official change 3")
            self.assertEqual(json.loads(git(folder, "show", tree + ":" + sync.STATE))["commit"], third)
        git(self.dev, "worktree", "remove", str(folder))

    def test_callback_checks_the_run_before_promotion_and_dispatch_recovery(self):
        self.official(2)
        self.invoke("integrate")
        row = self.runs[0]
        self.pass_run(row)
        before = sync.refs("origin", "refs/heads/sync/*")
        for changes in ({"repository": {"full_name": "other/next"}}, {"head_repository": {"full_name": "other/next"}},
                        {"workflow_id": 18}, {"path": ".github/workflows/test.yml"}, {"id": 2},
                        {"path": ".github/workflows/" + sync.PACKAGE + "@other"}, {"head_sha": self.initial},
                        {"head_branch": "main"},
                        {"event": "push"}, {"status": "in_progress"}, {"conclusion": "cancelled"},
                        {"display_title": "Next Windows publish " + row["headSha"]}):
            with self.subTest(changes=changes), patch.dict(self.run_fields, changes):
                with self.assertRaises(ValueError):
                    sync.validated("finish", row["headBranch"], row["headSha"])
                self.assertEqual(git(self.origin, "rev-parse", "main"), self.initial)
                self.assertEqual(self.runs, [row])
        self.assertEqual(sync.refs("origin", "refs/heads/sync/*"), before)
        self.fail_dispatch = "test.yml"
        with patch.dict(self.run_fields, {"path": ".github/workflows/" + sync.PACKAGE + "@" + row["headBranch"]}):
            with self.assertRaisesRegex(RuntimeError, "interrupted"):
                self.invoke("finish")
        self.checked_main()
        self.fail_dispatch = None
        with patch.dict(self.run_fields, {"workflow_id": 18}), self.assertRaises(ValueError):
            self.invoke("finish")
        self.assertEqual(len(self.runs), 2)
        self.assertEqual(sync.refs("origin", "refs/heads/sync/*"), before)
        self.invoke("finish")
        self.invoke("finish")
        self.assertEqual(len(self.runs), 5)

    def test_partial_dispatch_then_new_main_requires_evidence_for_missing_runs(self):
        self.official(2)
        self.invoke("integrate")
        self.pass_run(self.runs[0])
        self.lost_reply = "test.yml"
        with self.assertRaisesRegex(RuntimeError, "receipt lost"):
            self.invoke("finish")
        self.checked_main()
        promoted = git(self.dev, "rev-parse", "HEAD")
        put(self.dev, "internal/fork/after.go", "package fork\n")
        successor = save(self.dev, "Next work after promotion")
        git(self.dev, "push", "-q", "origin", "HEAD:main")
        self.lost_reply = None
        with self.assertRaisesRegex(ValueError, "main|Main"):
            self.invoke("integrate")
        self.assertEqual(len(self.runs), 3)
        self.assertTrue(sync.refs("origin", sync.PINS + "*"))
        # The ordinary successor push runs cover the two missing workflows.
        for workflow in ("test-ui.yml", "upstream-alignment.yml"):
            self.gh("workflow", "run", workflow, "-R", sync.NEXT, "--ref", "main")
            self.runs[-1]["event"] = "push"
        self.invoke("integrate")
        self.assertEqual([r["headSha"] for r in self.runs], [promoted] * 3 + [successor] * 2)
        self.assertEqual(git(self.origin, "rev-parse", "main"), successor)
        self.assertFalse(sync.refs("origin", "refs/heads/sync/*"))

    def test_cleanup_only_deletes_reconstructed_candidate_refs(self):
        self.official(2)
        self.invoke("integrate")
        row = self.runs[0]
        prefix = sync.CANDIDATES + "v0.1.2-"
        others = {prefix + "notes": row["headSha"], prefix + "123456789abc": self.initial}
        for ref, sha in others.items():
            git(self.dev, "push", "-q", "origin", sha + ":" + ref)
        self.pass_run(row)
        self.invoke("finish")
        self.assertEqual(sync.refs("origin", "refs/heads/sync/*"), others)

    def test_ref_creation_and_cleanup_race_with_another_writer(self):
        self.official(2)
        ref = sync.CANDIDATES + "v0.1.2-" + self.initial[:12]
        read_refs = sync.refs

        def concurrent_creation(remote, pattern):
            result = read_refs(remote, pattern)
            if pattern == ref and not result:
                git(self.dev, "push", "-q", "origin", self.initial + ":" + ref)
            return result

        with patch.object(sync, "refs", concurrent_creation), self.assertRaises(subprocess.CalledProcessError):
            self.invoke("integrate")
        self.assertEqual(sync.refs("origin", ref), {ref: self.initial})
        self.assertEqual(self.runs, [])
        git(self.dev, "push", "-q", "origin", ":" + ref)
        self.invoke("integrate")
        row = self.runs[0]
        self.pass_run(row)
        git(self.dev, "switch", "-q", "--detach", row["headSha"])
        put(self.dev, "notes", "another writer's work\n")
        other = save(self.dev, "Extend the temporary branch")
        self.checked_main()
        original_git = sync.git

        def concurrent_update(*args, **kwargs):
            if args[0] == "push" and ":" + ref in args:
                git(self.dev, "push", "-q", "origin", other + ":" + ref)
            return original_git(*args, **kwargs)

        with patch.object(sync, "git", concurrent_update), self.assertRaises(subprocess.CalledProcessError):
            self.invoke("finish")
        self.assertTrue(sync.refs("origin", sync.PINS + "*"))
        self.assertEqual(git(self.origin, "rev-parse", "main"), row["headSha"])
        self.checked_main()
        self.invoke("finish")
        self.assertEqual(sync.refs("origin", "refs/heads/sync/*"), {ref: other})
        self.assertEqual(len(self.runs), 5)

    def test_branch_advances_inside_a_dispatch(self):
        self.official(2)
        self.invoke("integrate")
        row = self.runs[0]
        self.pass_run(row)
        git(self.dev, "switch", "-q", "--detach", row["headSha"])
        put(self.dev, "internal/fork/after.go", "package fork\n")
        successor = save(self.dev, "Concurrent successor")
        self.checked_main()

        def advance_before_actions_reads_ref(*args):
            if args[:3] == ("workflow", "run", "test-ui.yml"):
                git(self.dev, "push", "-q", "origin", successor + ":main")
            return self.gh(*args)

        with patch.object(sync, "gh", advance_before_actions_reads_ref), self.assertRaisesRegex(ValueError, "test-ui.yml"):
            self.invoke("finish")
        self.assertEqual(git(self.origin, "rev-parse", "main"), successor)
        self.assertEqual([(r["workflow"], r["headSha"]) for r in self.runs[1:]],
                         [(sync.PACKAGE, row["headSha"]), ("test.yml", row["headSha"]), ("test-ui.yml", successor)])
        self.assertTrue(sync.refs("origin", sync.PINS + "*"))

    def test_expired_artifact_gets_new_validation_on_the_same_candidate(self):
        self.official(2)
        self.invoke("integrate")
        first = self.runs[0]
        self.pass_run(first)
        self.expired_runs.add(first["databaseId"])
        with self.assertRaisesRegex(ValueError, "artifact"):
            self.invoke("finish")
        self.assertIn("fresh validation", self.invoke("integrate"))
        self.invoke("integrate")
        self.assertEqual([r["headSha"] for r in self.runs], [first["headSha"]] * 2)
        self.assertEqual(git(self.origin, "rev-parse", "main"), self.initial)
        self.pass_run(self.runs[1])
        self.invoke("finish")
        self.assertEqual(git(self.origin, "rev-parse", "main"), first["headSha"])
        self.assertFalse(sync.refs("origin", "refs/heads/sync/*"))

    def test_withdrawn_batch_cannot_promote_from_a_successful_callback(self):
        self.official(2)
        self.invoke("integrate")
        row = self.runs[0]
        self.pass_run(row)
        pin, = sync.refs("origin", sync.PINS + "*")

        def withdraw_after_validation(*args):
            result = self.gh(*args)
            if args[0] == "api" and args[1].endswith("/artifacts"):
                git(self.dev, "push", "-q", "origin", ":" + pin)
            return result

        with patch.object(sync, "gh", withdraw_after_validation), self.assertRaisesRegex(ValueError, "pin"):
            self.invoke("finish")
        self.assertEqual(self.runs, [row])
        self.assertEqual(git(self.origin, "rev-parse", "main"), self.initial)


if __name__ == "__main__":
    unittest.main()
