"""Track official release tags and prepare a linear Next candidate using Git objects."""
import argparse
import json
import os
import re
import runpy
import subprocess
import tempfile
import time
from pathlib import Path

UPSTREAM = "https://github.com/yetone/magpie.git"
NEXT = "xue-ding-e/Magpie-Next"
STATE = "build/next-upstream.json"
PACKAGE = "next-windows-package.yml"
TAG = r"v0\.1\.(?:0|[1-9][0-9]*)"
SHA = r"[a-f0-9]{40}"
PINS = "refs/heads/sync/pin-"
CANDIDATES = "refs/heads/sync/upstream-"
BOT = "github-actions[bot]"
EMAIL = "41898282+github-actions[bot]@users.noreply.github.com"


def git(*args, data=None, env=None):
    return subprocess.check_output(["git", *args], input=data, env=env)


def oid(*args):
    value = git(*args).decode().strip()
    if not re.fullmatch(SHA, value):
        raise ValueError("Expected one Git object ID")
    return value


def refs(remote, *patterns):
    rows = git("ls-remote", "--refs", remote, *patterns).decode().splitlines()
    return {ref: sha for sha, ref in (line.split("\t") for line in rows)}


def descends(base, head):
    result = subprocess.run(["git", "merge-base", "--is-ancestor", base, head])
    if result.returncode not in (0, 1):
        result.check_returncode()
    return result.returncode == 0


def resolve_tag(tag):
    if not re.fullmatch(TAG, tag):
        raise ValueError("Expected an official v0.1.N tag")
    git("fetch", "--quiet", "--no-tags", UPSTREAM, "refs/tags/" + tag)
    commit = oid("rev-parse", "--verify", "FETCH_HEAD^{commit}")
    return {"tag": tag, "commit": commit, "tree": oid("rev-parse", commit + "^{tree}")}


def latest_tag():
    names = (ref.removeprefix("refs/tags/") for ref in refs(UPSTREAM, "refs/tags/v0.1.*"))
    return max((name for name in names if re.fullmatch(TAG, name)), key=lambda name: int(name.split(".")[-1]))


def report(status, *lines):
    message = "\n".join([f"### Upstream sync — {status}", "", *lines])
    print(message, flush=True)
    if dest := os.getenv("GITHUB_STEP_SUMMARY"):
        with open(dest, "a", encoding="utf-8") as out:
            out.write(message + "\n\n")


def push_new(commit, ref):
    current = refs("origin", ref).get(ref)
    if current is None:
        # A branch created since ls-remote belongs to its creator, even if
        # an ordinary push could fast-forward it to our commit.
        try:
            git("push", "--force-with-lease=" + ref + ":", "origin", commit + ":" + ref)
        except subprocess.CalledProcessError:
            if refs("origin", ref).get(ref) != commit:
                raise
        current = refs("origin", ref).get(ref)
    if current != commit:
        raise ValueError("Remote branch already contains different work: " + ref)


def merge_result(main, base, target):
    # --merge-base supplies the last official commit despite Next's linear history.
    out = subprocess.run(["git", "merge-tree", "--write-tree", "--no-messages",
                          "-z", "--merge-base=" + base, main, target["commit"]], stdout=subprocess.PIPE)
    if out.returncode not in (0, 1):
        out.check_returncode()
    entries = out.stdout.rstrip(b"\0").split(b"\0")
    merged = entries[0].decode()
    if not re.fullmatch(SHA, merged):
        raise ValueError("Invalid tree from Git")
    stages = entries[1:]
    if bool(stages) != bool(out.returncode) or any(
            not re.fullmatch(rb"[0-7]{6} [a-f0-9]{40} [123]\t.+", entry, re.S) for entry in stages):
        raise ValueError("Invalid conflict stages from Git")
    return merged, stages


def conflict_paths(stages):
    return list(dict.fromkeys(entry.split(b"\t", 1)[1] for entry in stages))


def prepare_review(main, base, target):
    # A local handoff only. Never write the primary checkout or replace a
    # prior resolution. Git's two-tree checkout also checks for local edits.
    if (git("rev-parse", "--absolute-git-dir").strip() ==
            git("rev-parse", "--path-format=absolute", "--git-common-dir").strip()):
        raise ValueError("Prepare requires a separate linked worktree")
    if (git("status", "--porcelain", "--ignored", "-z") or
            refs("origin", "refs/heads/main").get("refs/heads/main") != main):
        raise ValueError("Prepare requires a clean worktree at the current Next main")
    tree, stages = merge_result(main, base, target)
    paths = conflict_paths(stages)
    # The merge tree contains Git's working copies with conflict markers.
    # Restore its exact stages, including adds, deletes and renamed paths.
    git("read-tree", "-m", "-u", main, tree)
    if paths:
        remove = [b"0 " + b"0" * 40 + b"\t" + path for path in paths]
        git("update-index", "-z", "--index-info", data=b"\0".join(remove + stages) + b"\0")
    recovered = git("ls-files", "-u", "-z").split(b"\0")[:-1]
    if sorted(recovered) != sorted(stages):
        raise ValueError("Recovered index differs from the reviewed conflict stages")
    report("local review", f"Next `{main}` · base `{base}` · {target['tag']} `{target['commit']}`",
           f"Official tree `{target['tree']}` · {len(paths)} unresolved paths",
           "Review the staged delta and repository controls. Record the new baseline after resolution.")


def review_controls(main, merged):
    changes = git("diff", "--name-only", "--no-renames", "-z", main, merged, "--").split(b"\0")
    # A candidate cannot replace the workflows or scripts that validate and promote it.
    return [os.fsdecode(p) for p in changes if p.startswith((b".github/", b"build/", b".agents/", b".codex/")) or
                p.rsplit(b"/", 1)[-1] in (b"AGENTS.md", b"CLAUDE.md") or
                p in (b".gitmodules", b".gitattributes", b"Makefile", b"Dockerfile")]


def ui_count(tree):
    inventory = git("ls-tree", "-rz", "--name-only", tree, "--", "internal/gui/tests").split(b"\0")
    tests = [p for p in inventory if p.endswith(b".test.cjs")]
    if not tests or any(p.count(b"/") != 3 for p in tests):
        return 0
    return len(tests)


# Amp orb startup scripts install system packages and replace /usr/local/go.
# Review a changed script again, even when the fork still leaves it out.
OMITTED = {
    b".agents/setup": "dbfcd7dbee871233300b7452290b2d2a15ebbb06",
    b".agents/resume": "2e436171721c1d96798eb5acb545d7d1cf747082",
}


def missing_files(tree, target):
    missing = git("diff", "--no-renames", "--diff-filter=D", "--name-only", "-z",
                  target["commit"], tree, "--").split(b"\0")[:-1]
    return [os.fsdecode(p) for p in missing if p not in OMITTED or
            oid("rev-parse", target["commit"] + ":" + os.fsdecode(p)) != OMITTED[p]]


def audit(head, state, tag):
    if tag and tag != state["tag"]:
        raise ValueError("Expected tag differs from the committed baseline")
    count = ui_count(head)
    if not count or count != state["ui_tests"]:
        raise ValueError(f"UI inventory differs from the baseline: found {count}")
    missing = missing_files(head, state)
    if missing:
        raise ValueError("Missing official files: " + repr(missing))
    # Upstream ships verbatim fixtures and generated bundles with whitespace.
    # Check all differences introduced by Next against those original bytes.
    git("diff", "--check", state["commit"], head, "--")
    # Compare with the official source, even for old Next changes that
    # merged cleanly this time. A shared fixture can drift just as an
    # extra fixture can when its page is replaced or repainted.
    def fixtures(status):
        paths = git("diff", "--no-renames", "--name-only", "-z", "--diff-filter=" + status,
                    state["commit"], head, "--", "internal/gui/tests").split(b"\0")
        return [os.fsdecode(p) for p in paths if p.endswith(b".test.cjs")]

    extra, changed = fixtures("A"), fixtures("MT")
    report("audited", f"Next {head} · official {state['tag']} ({state['commit']}) · {count} UI files",
           f"Next-only UI tests ({len(extra)}): " + json.dumps(extra, ensure_ascii=True),
           f"Next-modified UI tests ({len(changed)}): " + json.dumps(changed, ensure_ascii=True))


def candidate_tree(main, base, target):
    merged, stages = merge_result(main, base, target)
    reasons = []
    if stages:
        paths = conflict_paths(stages)
        reasons += [f"Text or tree conflicts ({len(paths)})", *map(os.fsdecode, paths)]
    controls = review_controls(main, merged)
    if controls:
        reasons += [f"Release or repository controls need review ({len(controls)})", *controls]
    if reasons:
        return None, reasons
    missing = missing_files(merged, target)
    if missing:
        return None, ["Missing official files", *missing]
    count = ui_count(merged)
    if not count:
        return None, ["UI test layout needs review"]
    state = dict(target, ui_tests=count)
    blob = oid_for_data((json.dumps(state, indent=2) + "\n").encode())
    with tempfile.TemporaryDirectory() as temp:
        env = dict(os.environ, GIT_INDEX_FILE=str(Path(temp) / "index"))
        git("read-tree", merged, env=env)
        git("update-index", "--add", "--cacheinfo", "100644," + blob + "," + STATE, env=env)
        tree = git("write-tree", env=env).decode().strip()
    return tree, []


def oid_for_data(data):
    return git("hash-object", "-w", "--stdin", data=data).decode().strip()


def candidate(main, tree, target):
    stamp = git("show", "-s", "--format=%cI", main).decode().strip()
    env = dict(os.environ, GIT_AUTHOR_NAME=BOT, GIT_COMMITTER_NAME=BOT, GIT_AUTHOR_EMAIL=EMAIL,
               GIT_COMMITTER_EMAIL=EMAIL, GIT_AUTHOR_DATE=stamp, GIT_COMMITTER_DATE=stamp)
    message = (f"chore(upstream): sync {target['tag']}\n\nOfficial-Commit: {target['commit']}\n"
               f"Official-Tree: {target['tree']}\n")
    return git("commit-tree", tree, "-p", main, data=message.encode(), env=env).decode().strip()


def gh(*args):
    return subprocess.check_output(["gh", *args], text=True).strip()


def matching_run(workflow, branch, commit, publish=False, *, push_only=False, after=0):
    rows = json.loads(gh("run", "list", "-R", NEXT, "--workflow", workflow, "--branch", branch,
                         "--commit", commit, "--limit", "50", "--json",
                         "headSha,headBranch,event,displayTitle,status,conclusion,databaseId,number,url"))
    titles = {"Next Windows " + ("publish" if publish else "validate") + " " + commit}
    if branch == "main" and not publish:
        # The release may have become public between dispatch and retry.
        titles.add("Next Windows publish " + commit)
    for row in rows:
        if (row["headSha"], row["headBranch"]) != (commit, branch) or row["number"] <= after:
            continue
        # Once main is promoted we are reconciling dispatch receipts. A
        # failing main check has its own run and keeps its reported result.
        if branch != "main" and row["status"] == "completed" and row["conclusion"] != "success":
            continue
        if row["event"] == "push" and branch == "main":
            return row
        if not push_only and row["event"] == "workflow_dispatch" and (workflow != PACKAGE or row["displayTitle"] in titles):
            return row
    return None


def dispatch(workflow, branch, commit, publish=False, *, after=0):
    previous = matching_run(workflow, branch, commit, publish, after=after)
    if previous:
        print(previous["url"], flush=True)
        return previous
    ref = "refs/heads/" + branch
    if refs("origin", ref).get(ref) != commit:
        raise ValueError("Branch moved before dispatch: " + branch)
    fields = []
    if workflow == PACKAGE:
        fields = ["-f", "publish=" + str(publish).lower(), "-f", "expected_sha=" + commit]
    print(gh("workflow", "run", workflow, "-R", NEXT, "--ref", branch, *fields), flush=True)
    # Dispatch addresses a branch. Confirm which SHA Actions actually queued
    # before acknowledging this workflow or releasing the batch pin.
    for delay in (0, 1, 2, 4, 8):
        if delay:
            time.sleep(delay)
        row = matching_run(workflow, branch, commit, publish, after=after)
        if row:
            return row
        if refs("origin", ref).get(ref) != commit:
            break
    raise ValueError(f"No {workflow} run confirmed on {branch} at {commit}")


def dispatch_main(commit, publish, main):
    # GITHUB_TOKEN pushes do not start the normal push workflows. If dispatch
    # fails partway, the pin stays until a retry finds all four runs.
    for workflow in (PACKAGE, "test.yml", "test-ui.yml", "upstream-alignment.yml"):
        publish_run = workflow == PACKAGE and publish
        if main == commit:
            dispatch(workflow, "main", commit, publish_run)
        elif not (matching_run(workflow, "main", commit, publish_run)
                  or matching_run(workflow, "main", main, push_only=True)):
            # A main-only dispatch can no longer target the old SHA. A normal
            # push of its descendant runs its own release and validation gates.
            raise ValueError(f"Main advanced to {main}; missing {workflow} for {commit} or the successor push")


def candidate_parent(tip, main, pin_tip, target):
    parents = git("rev-list", "--parents", "-1", tip).decode().split()
    if len(parents) != 2:
        return None
    parent = parents[1]
    if not descends(pin_tip, parent) or not descends(parent, main):
        return None
    old = json.loads(git("show", parent + ":" + STATE))
    if old["commit"] == target["commit"] or not descends(old["commit"], target["commit"]):
        return None
    tree, _ = candidate_tree(parent, old["commit"], target)
    if tree and candidate(parent, tree, target) == tip:
        return parent
    return None


def clean_batch(main, target, pin, pin_tip):
    prefix = CANDIDATES + target["tag"] + "-"
    owned = {pin: pin_tip}
    for ref, tip in refs("origin", prefix + "*").items():
        if not re.fullmatch(r"[0-9a-f]{12}", ref.removeprefix(prefix)):
            continue
        git("fetch", "--quiet", "--no-tags", "origin", ref)
        if oid("rev-parse", "FETCH_HEAD^{commit}") != tip:
            continue
        parent = candidate_parent(tip, main, pin_tip, target)
        if parent and ref == prefix + parent[:12]:
            owned[ref] = tip
    # Only delete the exact tips we reconstructed. Keep the pin if any ref
    # changes while Git is negotiating the cleanup.
    git("push", "--atomic", *["--force-with-lease=" + ref + ":" + tip for ref, tip in owned.items()],
        "origin", *[":" + ref for ref in owned])


def impact(commit):
    tag = gh("api", f"repos/{NEXT}/releases/latest", "--jq", ".tag_name")
    if not re.fullmatch(r"next-[a-f0-9]{12}", tag):
        raise ValueError("Unexpected published tag")
    git("fetch", "--quiet", "--no-tags", "origin", "refs/tags/" + tag)
    released = oid("rev-parse", "FETCH_HEAD^{commit}")
    if released[:12] != tag[5:] or not descends(released, "HEAD"):
        raise ValueError("Published baseline does not match main")
    classify = runpy.run_path(str(Path(__file__).with_name("next-package-impact.py")))["classify"]
    if descends(commit, released):
        return classify(b"")
    return classify(git("diff", "--raw", "--no-abbrev", "--no-renames", "-z", released, commit, "--"))


def validated(mode, branch, commit):
    notice = None
    if mode == "finish":
        payload = json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_text(encoding="utf-8"))
        notice = payload["workflow_run"]
        if (payload["action"], payload["repository"]["full_name"], notice["head_repository"]["full_name"],
                notice["event"], notice["conclusion"]) != ("completed", NEXT, NEXT, "workflow_dispatch", "success"):
            raise ValueError("Unexpected package workflow notification")
        if (notice["head_branch"], notice["head_sha"]) != (branch, commit):
            report("superseded validation", f"Expected `{branch}` at `{commit}`")
            return False
        run_id = int(notice["id"])
    else:
        previous = dispatch(PACKAGE, branch, commit)
        if previous["status"] != "completed":
            return False
        run_id = int(previous["databaseId"])

    endpoint = f"repos/{NEXT}/actions/runs/{run_id}"
    run = json.loads(gh("api", endpoint))
    workflow = json.loads(gh("api", f"repos/{NEXT}/actions/workflows/{PACKAGE}"))
    path = ".github/workflows/" + PACKAGE
    run_path, qualified, ref = run["path"].partition("@")
    source = (run["repository"]["full_name"], run["head_repository"]["full_name"], run["head_branch"], run["head_sha"])
    if (source != (NEXT, NEXT, branch, commit) or run["id"] != run_id
            or workflow["path"] != path or run_path != path or run["workflow_id"] != workflow["id"]
            or (notice is not None and notice["workflow_id"] != workflow["id"])
            or (qualified and ref not in (branch, "refs/heads/" + branch, commit))
            or run["display_title"] != "Next Windows validate " + commit
            or (run["event"], run["status"], run["conclusion"]) != ("workflow_dispatch", "completed", "success")):
        raise ValueError("Candidate did not pass its package workflow")
    name = "magpie-next-windows-" + commit
    artifacts = json.loads(gh("api", endpoint + "/artifacts", "--method", "GET", "-f", "name=" + name))["artifacts"]
    if not any(a["name"] == name and a["expired"] is False for a in artifacts):
        if mode == "integrate":
            # A retry after artifact retention needs fresh evidence on the
            # same candidate. Its own successful callback can resume the batch.
            dispatch(PACKAGE, branch, commit, after=run["run_number"])
            report("awaiting fresh validation", f"Candidate `{commit}`")
            return False
        raise ValueError("Candidate has no source-pinned Windows artifact")
    return True


def run():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=["preview", "prepare", "audit", "integrate", "finish"])
    parser.add_argument("--tag", default="")
    args = parser.parse_args()
    write = args.mode in ("integrate", "finish")
    main = oid("rev-parse", "HEAD")
    if write and (os.getenv("GITHUB_REPOSITORY") != NEXT or os.getenv("GITHUB_REF") != "refs/heads/main"
                  or refs("origin", "refs/heads/main").get("refs/heads/main") != main):
        raise ValueError("Updates must run on the current Next main")
    base = json.loads(git("show", main + ":" + STATE))
    if not re.fullmatch(SHA, base["commit"]) or not re.fullmatch(SHA, base["tree"]) or not re.fullmatch(TAG, base["tag"]):
        raise ValueError("Invalid source baseline")
    recorded = resolve_tag(base["tag"])
    if (recorded["commit"], recorded["tree"]) != (base["commit"], base["tree"]):
        raise ValueError("Recorded official source no longer matches its tag")
    if args.mode == "audit":
        audit(main, base, args.tag)
        return
    pins = refs("origin", PINS + "*")
    if len(pins) > 1:
        raise ValueError("Multiple pending batches need review")
    pin = next(iter(pins), "")
    if not pin and args.mode == "finish":
        return
    if args.mode == "prepare" and not pin and not args.tag:
        raise ValueError("Prepare needs an existing pin or an explicit official tag")
    tag = args.tag
    if pin:
        match = re.fullmatch(re.escape(PINS) + "(" + TAG + ")-(" + SHA + ")", pin)
        if not match or tag and match[1] != tag or not descends(pins[pin], main):
            raise ValueError("Pending batch does not match requested tag or current history")
        tag = match[1]
    tag = tag or latest_tag()
    target = recorded if tag == base["tag"] else resolve_tag(tag)
    if pin and not pin.endswith("-" + target["commit"]):
        raise ValueError("The pending official tag moved")
    if pin:
        start = json.loads(git("show", pins[pin] + ":" + STATE))["commit"]
        if start == target["commit"] or not descends(start, target["commit"]):
            raise ValueError("The pin does not start before its official target")
    prefix = CANDIDATES + target["tag"] + "-"
    source = f"Next `{main}` · previous `{base['tag']}` · target `{target['tag']}` (`{target['commit']}`)"
    if pin and args.mode == "preview":
        latest = latest_tag()
        source += f"\n\nPinned from {pins[pin]}. Latest official tag {latest}."
        if latest != tag:
            source += " Complete the pinned batch before starting another."
    if descends(target["commit"], base["commit"]):
        report("current", source)
        if not pin or not write:
            return
        # A later Next commit can already be on main when a partial dispatch
        # is retried. Recover the actual promoted SHA from the state change.
        history = git("rev-list", "--first-parent", pins[pin] + ".." + main, "--", STATE).decode().splitlines()
        for promoted in history:
            parent = candidate_parent(promoted, main, pins[pin], target)
            if parent:
                branch = (prefix + parent[:12]).removeprefix("refs/heads/")
                if not validated(args.mode, branch, promoted):
                    return
                _, publish, _ = impact(promoted)
                dispatch_main(promoted, publish, main)
                break
        else:
            # A maintainer incorporated this batch separately. Only an
            # integration request can close it without a matching callback.
            if args.mode == "finish":
                return
        clean_batch(main, target, pin, pins[pin])
        return
    if not descends(base["commit"], target["commit"]):
        raise ValueError("Official history diverged from the recorded source")
    if args.mode == "prepare":
        prepare_review(main, base["commit"], target)
        return
    if not pin and args.mode == "integrate":
        pin = PINS + target["tag"] + "-" + target["commit"]
        push_new(main, pin)
        pins[pin] = main
    tree, conflicts = candidate_tree(main, base["commit"], target)
    if conflicts:
        if os.getenv("GITHUB_ACTIONS") == "true":
            print(f"::warning title=Next upstream review required::{tag} needs manual review. See the job summary.")
        report("manual review", source,
               "Use $magpie-next-upstream-sync in a fresh linked worktree to recover this batch.",
               "", *["    " + p.replace("\r", "\\r").replace("\n", "\\n") for p in conflicts])
        if args.mode == "integrate":
            raise SystemExit(1)
        return
    commit = candidate(main, tree, target)
    branch = prefix + main[:12]
    name = branch.removeprefix("refs/heads/")
    report("clean candidate", source, f"Candidate `{commit}` · parent `{main}`")
    if not write:
        return
    _, publish, reason = impact(commit)
    if args.mode == "integrate":
        push_new(commit, branch)
    if not validated(args.mode, name, commit):
        return
    expected = {pin: pins[pin], branch: commit, "refs/heads/main": main}
    if refs("origin", *expected) != expected:
        raise ValueError("The batch pin, candidate or main moved during validation")
    git("push", "origin", commit + ":refs/heads/main")
    if refs("origin", "refs/heads/main").get("refs/heads/main") != commit:
        raise ValueError("Main advanced before dispatch")
    dispatch_main(commit, publish, commit)
    report("promoted", source, f"Main `{commit}` · {reason}")
    clean_batch(commit, target, pin, pins[pin])


if __name__ == "__main__":
    run()
