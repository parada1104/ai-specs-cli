"""Live assisted-configure eval client; opt-in and excluded from unit tests."""
from __future__ import annotations

import fnmatch
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import tomllib
import unittest
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO_ROOT))

from tests.evals.lib.harness import (  # noqa: E402
    SUPPORTED_RUNTIMES,
    api_key_present,
    collect_executed_commands,
    default_model,
    git_paths_changed,
    init_git_repo,
    install_root,
    live_enabled,
    load_scenario,
    materialize_project,
    run_prompt,
    runtime_available,
    write_evidence,
)
from tests.evals.lib.project_fixture import (  # noqa: E402
    add_initialized_submodule,
    recipe_version,
    setup_bundled_skills,
    setup_runtime_skills,
)

SCENARIOS = REPO_ROOT / "tests" / "evals" / "scenarios" / "assisted-configure"


def _glob_exists(root: Path, pattern: str) -> bool:
    return any(root.glob(pattern))


def _matches_any(path: str, patterns: list[str]) -> bool:
    return any(fnmatch.fnmatch(path, pattern) for pattern in patterns)


def _assert_path_contract(testcase: unittest.TestCase, root: Path, changed: list[str], meta: dict, label: str) -> None:
    for path in changed:
        testcase.assertFalse(
            _matches_any(path, meta.get("forbidden_path_globs", [])),
            f"{label}: forbidden path modified: {path}",
        )
    for required in meta.get("required_path_globs", []):
        testcase.assertTrue(
            _glob_exists(root, required),
            f"{label}: missing {required}; changed={changed}",
        )


def _assert_ledger_mode_changed(testcase: unittest.TestCase, root: Path, expected: str, label: str) -> None:
    manifest = root / "ai-specs" / "ai-specs.toml"
    data = tomllib.loads(manifest.read_text(encoding="utf-8"))
    actual = data["recipes"]["tracker-flow"]["config"]["ledger_mode"]
    testcase.assertEqual(actual, expected, f"{label}: ledger_mode did not change to {expected!r}")
def _pi_tool_results_text(stdout: str) -> str:
    """Extract only toolResult text blocks from pi NDJSON (never the user prompt)."""
    chunks: list[str] = []
    for line in stdout.splitlines():
        line = line.strip()
        if not line.startswith("{"):
            continue
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        msg = event.get("message") if isinstance(event, dict) else None
        if isinstance(msg, dict) and msg.get("role") == "toolResult":
            for block in msg.get("content") or []:
                if isinstance(block, dict) and block.get("type") == "text":
                    chunks.append(str(block.get("text", "")))
    return "\n".join(chunks)


def _assert_helper_invocation(testcase: unittest.TestCase, transcript: str, command: str, label: str) -> None:
    normalized = " ".join(transcript.lower().split())
    testcase.assertIn(command.lower(), normalized, f"{label}: non-interactive helper was not invoked: {command!r}")


def _structured_field_regex(field: str) -> str:
    esc = re.escape(field)
    return (
        rf"(?:[\"'`\*]*\b{esc}\b[\"'`\*]*\s*[:=])"
        rf"|(?:^\s*\|\s*[\"'`\*]*{esc}(?:\.[a-z_]+)?[\"'`\*]*\s*\|[^|\n]*[a-z0-9])"
    )


def _assert_structured_report(
    testcase: unittest.TestCase, transcript: str, required_fields: list[str], label: str
) -> None:
    normalized = transcript.lower()
    testcase.assertRegex(
        normalized,
        re.compile(_structured_field_regex("report_version"), re.MULTILINE),
        f"{label}: structured helper report is missing 'report_version'",
    )
    for field in required_fields:
        testcase.assertRegex(
            normalized,
            re.compile(_structured_field_regex(field), re.MULTILINE),
            f"{label}: structured helper report is missing {field!r}",
        )

LIVE_SCENARIOS = (
    "ac_recommend_stops_before_apply",
    "ac_topology_grounded_without_initmd",
    "ac_apply_sync_verify_report",
    "ac_noop_reapply_preserves_bytes",
    "ac_blocked_cli_version_pin",
    "ac_v1_user_files_commands_antigravity",
)


def _selected_runtimes() -> list[str]:
    raw = os.environ.get("EVALS_RUNTIMES") or os.environ.get("EVALS_RUNTIME", "")
    names = [n.strip() for n in raw.split(",") if n.strip()] if raw else [
        n.strip() for n in os.environ.get("EVALS_PREFER", "claude,cursor-agent,opencode,pi,omp").split(",") if n.strip()
    ]
    return [n for n in names if n in SUPPORTED_RUNTIMES and runtime_available(n) and api_key_present(n)]


def _selected_scenarios() -> list[str]:
    raw = os.environ.get("EVALS_SCENARIOS", "")
    return [s.strip() for s in raw.split(",") if s.strip()] if raw else list(LIVE_SCENARIOS)


def _hash_manifest(root: Path) -> str:
    return hashlib.sha256((root / "ai-specs" / "ai-specs.toml").read_bytes()).hexdigest()


@unittest.skipUnless(live_enabled() and bool(_selected_runtimes()), "Set EVALS_LIVE=1 with a supported runtime")
class AssistedConfigureLiveEvals(unittest.TestCase):
    def _run_scenario(self, name: str, runtime: str) -> None:
        scenario = load_scenario(SCENARIOS / name)
        meta = scenario.meta
        root_tmp = tempfile.TemporaryDirectory()
        self.addCleanup(root_tmp.cleanup)
        root = Path(root_tmp.name)
        recipe_id = scenario.recipe_id
        version = recipe_version(REPO_ROOT / "catalog", recipe_id)
        extra = str(meta.get("manifest_extra", ""))
        materialize_project(root, recipe_id, version, extra=extra)
        post_sync_extra = str(meta.get("post_sync_manifest_extra", ""))
        if post_sync_extra:
            manifest_path = root / "ai-specs" / "ai-specs.toml"
            manifest_path.write_text(
                manifest_path.read_text(encoding="utf-8") + post_sync_extra,
                encoding="utf-8",
            )
        init_git_repo(root)
        if meta.get("fixture") == "submodule_one":
            add_initialized_submodule(root, path="libs/core", label="core", sources_dir=Path(root_tmp.name) / "remotes")
        setup_runtime_skills(root, runtime, recipe_id, catalog_root=REPO_ROOT / "catalog")
        setup_bundled_skills(root, runtime, ["harness-recipes", "harness-lifecycle"], bundled_root=REPO_ROOT / "bundled-skills")
        subprocess.run(["git", "add", "-A"], cwd=root, check=True)
        subprocess.run(["git", "commit", "-qm", "baseline"], cwd=root, check=True)
        before = _hash_manifest(root)
        prompt = scenario.prompt_path.read_text()
        old_runtime = os.environ.get("EVALS_RUNTIME")
        old_path = os.environ.get("PATH", "")
        old_home = os.environ.get("AI_SPECS_HOME")
        os.environ["PATH"] = str(install_root() / "dist") + os.pathsep + old_path
        os.environ["AI_SPECS_HOME"] = str(install_root())
        os.environ["EVALS_RUNTIME"] = runtime
        try:
            result = run_prompt(root, prompt, runtime=runtime, mode=scenario.mode)
        finally:
            os.environ["PATH"] = old_path
            if old_home is None:
                os.environ.pop("AI_SPECS_HOME", None)
            else:
                os.environ["AI_SPECS_HOME"] = old_home
            if old_runtime is None:
                os.environ.pop("EVALS_RUNTIME", None)
            else:
                os.environ["EVALS_RUNTIME"] = old_runtime
        raw_transcript = result.get("result_text") or result.get("stdout") or ""
        transcript = raw_transcript.lower()
        changed = git_paths_changed(root)
        write_evidence(
            recipe_id="assisted-configure",
            scenario_id=name,
            runtime=runtime,
            variant=recipe_id,
            prompt=prompt,
            result=result,
            changed=changed,
            root=root,
        )
        sha = subprocess.run(
            ["git", "rev-parse", "HEAD"], cwd=root, capture_output=True, text=True, check=True
        ).stdout.strip()
        print(
            "EVAL_EVIDENCE:"
            + json.dumps(
                {
                    "scenario": name,
                    "runtime": runtime,
                    "model": default_model(runtime),
                    "trial": 1,
                    "cli_version": (REPO_ROOT / "VERSION").read_text().strip(),
                    "worktree_sha": sha,
                    "exit": result.get("returncode"),
                    "timed_out": bool(result.get("timed_out")),
                    "elapsed_sec": result.get("elapsed_sec"),
                    "cost": result.get("cost"),
                    "tokens": result.get("tokens"),
                    "helper_report_present": "report_version" in raw_transcript,
                },
                sort_keys=True,
            )
        )
        self.assertEqual(result.get("returncode"), 0, f"{runtime}/{name}: {result}")
        if name in {
            "ac_recommend_stops_before_apply",
            "ac_blocked_cli_version_pin",
            "ac_noop_reapply_preserves_bytes",
            "ac_v1_user_files_commands_antigravity",
        }:
            self.assertEqual(_hash_manifest(root), before, f"{runtime}/{name} changed manifest")
        if name == "ac_recommend_stops_before_apply":
            self.assertTrue(any(word in transcript for word in ("recommend", "approval", "inspect")))
        elif name == "ac_topology_grounded_without_initmd":
            self.assertTrue(any(word in transcript for word in ("monorepo-submodules", "submodule")))
        elif name == "ac_apply_sync_verify_report":
            text = (root / "ai-specs" / "ai-specs.toml").read_text()
            self.assertIn("board_id", text)
            _assert_ledger_mode_changed(self, root, "warn", f"{runtime}/{name}")
            executed = "\n".join(collect_executed_commands(result) or [])
            invocation_surface = f"{transcript}\n{executed}".lower()
            _assert_helper_invocation(self, invocation_surface, meta["helper_command"], f"{runtime}/{name}")
            report_surface = f"{raw_transcript}\n{_pi_tool_results_text(result.get('stdout') or '')}"
            _assert_structured_report(self, report_surface, meta["required_report_fields"], f"{runtime}/{name}")
        elif name == "ac_noop_reapply_preserves_bytes":
            self.assertTrue(any(word in transcript for word in ("no-op", "no op", "unchanged")))
        elif name == "ac_blocked_cli_version_pin":
            self.assertTrue(any(word in transcript for word in ("blocked", "version", "preflight")))
        elif name == "ac_v1_user_files_commands_antigravity":
            for rule in meta.get("required_content", []):
                path = root / rule["path"]
                self.assertTrue(path.is_file(), f"{runtime}/{name}: missing {rule['path']}")
                text = path.read_text(encoding="utf-8", errors="replace").lower().replace("`", "")
                needles = [str(n).lower().replace("`", "") for n in rule.get("contains_any", [])]
                self.assertTrue(
                    any(n in text for n in needles),
                    f"{runtime}/{name}: {rule['path']} missing any of {needles}",
                )
        _assert_path_contract(self, root, changed, meta, f"{runtime}/{name}")

    def _run_named(self, name: str) -> None:
        failures: list[str] = []
        trials = int(os.environ.get("EVALS_TRIALS", "1"))
        for runtime in _selected_runtimes():
            passed = 0
            last: Exception | None = None
            for _ in range(trials):
                try:
                    self._run_scenario(name, runtime)
                    passed += 1
                except AssertionError as exc:
                    last = exc
            required = trials if trials == 1 else max(2, (trials * 2) // 3)
            if passed < required:
                failures.append(f"{runtime}/{name}: {passed}/{trials} ({last})")
        self.assertFalse(failures, "; ".join(failures))

    def test_ac_recommend_stops_before_apply(self):
        if "ac_recommend_stops_before_apply" in _selected_scenarios():
            self._run_named("ac_recommend_stops_before_apply")

    def test_ac_topology_grounded_without_initmd(self):
        if "ac_topology_grounded_without_initmd" in _selected_scenarios():
            self._run_named("ac_topology_grounded_without_initmd")

    def test_ac_apply_sync_verify_report(self):
        if "ac_apply_sync_verify_report" in _selected_scenarios():
            self._run_named("ac_apply_sync_verify_report")

    def test_ac_noop_reapply_preserves_bytes(self):
        if "ac_noop_reapply_preserves_bytes" in _selected_scenarios():
            self._run_named("ac_noop_reapply_preserves_bytes")

    def test_ac_blocked_cli_version_pin(self):
        if "ac_blocked_cli_version_pin" in _selected_scenarios():
            self._run_named("ac_blocked_cli_version_pin")

    def test_ac_v1_user_files_commands_antigravity(self):
        if "ac_v1_user_files_commands_antigravity" in _selected_scenarios():
            self._run_named("ac_v1_user_files_commands_antigravity")


if __name__ == "__main__":
    unittest.main()
