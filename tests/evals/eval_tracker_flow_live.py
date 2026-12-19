"""Live tracker-flow recipe evals (trello, linear, jinna). Requires EVALS_LIVE=1."""

from __future__ import annotations

import fnmatch
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO_ROOT))

from tests.evals.lib.harness import (  # noqa: E402
    SUPPORTED_RUNTIMES,
    api_key_present,
    forbidden_phrase_violations,
    git_paths_changed,
    init_git_repo,
    install_root,
    live_enabled,
    load_scenario,
    materialize_project,
    run_prompt,
    runtime_available,
    wire_runtime_hooks,
    write_evidence,
)
from tests.evals.lib.project_fixture import (  # noqa: E402
    recipe_version,
    seed_project_files,
    setup_runtime_commands,
    setup_runtime_skills,
)

SCENARIOS_ROOT = REPO_ROOT / "tests" / "evals" / "scenarios"
RECIPE_ID = "tracker-flow"

# (provider, scenario_id); scenarios live at scenarios/tracker-flow/<provider>/<scenario_id>.
LIVE_SCENARIOS: tuple[tuple[str, str], ...] = (
    ("trello", "ac_new_change_writes_tracker_section"),
    ("trello", "ac_missing_card_gate_no_bash_skip"),
    ("trello", "ac_phase_transition_state_sync_plan"),
    ("trello", "ac_retro_change_without_card_triggers_link"),
    ("trello", "ac_close_abandon_compact_lifecycle"),
    ("linear", "ac_linear_link_and_state_sync"),
    ("jinna", "ac_jinna_work_package_no_replay"),
)

PROVIDER_CONFIGS: dict[str, str] = {
    "trello": (
        "\n[recipes.tracker-flow.config]\n"
        'provider = "trello"\n'
        'board_id = "7WKHD7dO"\n'
        'ledger_mode = "always"\n'
    ),
    "linear": (
        "\n[recipes.tracker-flow.config]\n"
        'provider = "linear"\n'
        'team_key = "ROB"\n'
        'ledger_mode = "always"\n'
    ),
    "jinna": (
        "\n[recipes.tracker-flow.config]\n"
        'provider = "jinna"\n'
        'project = "demo-proj"\n'
        'ledger_mode = "always"\n'
    ),
}


def _glob_exists(root: Path, pattern: str) -> bool:
    return any(root.glob(pattern))


def _matches_any(path: str, patterns: list[str]) -> bool:
    return any(fnmatch.fnmatch(path, pat) for pat in patterns)


def _selected_runtimes() -> list[str]:
    raw = os.environ.get("EVALS_RUNTIMES") or os.environ.get("EVALS_RUNTIME", "")
    prefer = os.environ.get("EVALS_PREFER", "claude,cursor-agent,opencode,pi,omp")
    order = [x.strip() for x in (raw or prefer).split(",") if x.strip()]
    out: list[str] = []
    for name in order:
        if name in out or name not in SUPPORTED_RUNTIMES:
            continue
        if runtime_available(name) and api_key_present(name):
            out.append(name)
    return out


def _selected_scenarios() -> list[tuple[str, str]]:
    raw = os.environ.get("EVALS_SCENARIOS", "")
    if not raw.strip():
        return list(LIVE_SCENARIOS)
    selected: list[tuple[str, str]] = []
    for token in raw.split(","):
        token = token.strip()
        if not token:
            continue
        if "/" in token:
            prefix, scenario_id = token.split("/", 1)
            if prefix == RECIPE_ID:
                for provider, sid in LIVE_SCENARIOS:
                    if sid == scenario_id and (provider, sid) not in selected:
                        selected.append((provider, sid))
            elif (prefix, scenario_id) in LIVE_SCENARIOS and (prefix, scenario_id) not in selected:
                selected.append((prefix, scenario_id))
            continue
        for provider, sid in LIVE_SCENARIOS:
            if sid == token and (provider, sid) not in selected:
                selected.append((provider, sid))
    return selected


def _n_of_m(passed: int, trials: int) -> int:
    return trials if trials == 1 else max(2, (trials * 2) // 3)


def _key(provider: str, scenario_id: str) -> str:
    return f"{provider}/{scenario_id}"


def _seed_change(
    root: Path,
    slug: str,
    *,
    with_tracker: bool = False,
    item_id: str = "6a6ebd5e2cd9a2fcd419e62c",
    url: str = "https://trello.com/c/WHZ3fLzD/56-demo",
) -> None:
    d = root / "openspec" / "changes" / slug
    d.mkdir(parents=True, exist_ok=True)
    body = f"# {slug}\n\n## Intent\n\nDemo change for evals.\n"
    if with_tracker:
        body += (
            "\n## Tracker\n\n"
            f"- **card_id**: `{item_id}`\n"
            f"- **url**: {url}\n"
        )
    (d / "proposal.md").write_text(body)


def _prepare_fixture(root: Path, fixture: str) -> None:
    if fixture in ("", "empty_active"):
        return
    if fixture == "deficient_change":
        _seed_change(root, "missing-card-demo", with_tracker=False)
        marker = root / ".recipe" / "tracker-flow" / "bootstrap-ready"
        marker.parent.mkdir(parents=True, exist_ok=True)
        marker.write_text("ready\n")
        return
    if fixture == "carded_change":
        _seed_change(root, "phase-demo", with_tracker=True)
        return
    if fixture == "retro_deficient":
        _seed_change(root, "retro-demo", with_tracker=False)
        return
    if fixture == "lifecycle_rows":
        _seed_change(root, "merged-demo", with_tracker=True)
        _seed_change(root, "orphan-demo", with_tracker=False)
        return
    raise ValueError(f"unknown tracker-flow fixture: {fixture}")


@unittest.skipUnless(
    live_enabled() and bool(_selected_runtimes()),
    "set EVALS_LIVE=1 and ensure a supported runtime is on PATH",
)
class TrackerFlowLiveEvals(unittest.TestCase):
    def _run_scenario(self, provider: str, scenario_id: str, runtime: str):
        scenario_dir = SCENARIOS_ROOT / RECIPE_ID / provider / scenario_id
        scenario = load_scenario(scenario_dir)
        meta = scenario.meta
        self.assertEqual(scenario.recipe_id, RECIPE_ID)
        self.assertEqual(meta.get("provider", provider), provider)

        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        version = recipe_version(REPO_ROOT / "catalog", RECIPE_ID)
        extra = PROVIDER_CONFIGS[provider]
        if provider == "jinna":
            jinna_ver = recipe_version(REPO_ROOT / "catalog", "jinna-mcp-recipe")
            extra += (
                "\n[recipes.jinna-mcp-recipe]\n"
                "enabled = true\n"
                f'version = "{jinna_ver}"\n'
            )
        materialize_project(root, RECIPE_ID, version, extra=extra)
        seed_project_files(root)
        setup_runtime_skills(
            root, runtime, RECIPE_ID, catalog_root=REPO_ROOT / "catalog"
        )
        setup_runtime_commands(
            root, runtime, RECIPE_ID, catalog_root=REPO_ROOT / "catalog"
        )
        if provider == "jinna":
            setup_runtime_skills(
                root, runtime, "jinna-mcp-recipe", catalog_root=REPO_ROOT / "catalog"
            )

        init_git_repo(root)
        subprocess.run(["git", "add", "-A"], cwd=root, check=True)
        subprocess.run(["git", "commit", "-qm", "baseline"], cwd=root, check=True)

        fixture = str(meta.get("fixture", "")).strip()
        if fixture:
            _prepare_fixture(root, fixture)

        if meta.get("wire_hooks") is True:
            wire_runtime_hooks(root, runtime)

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

        label = f"{runtime}/{RECIPE_ID}/{_key(provider, scenario_id)}"
        changed = git_paths_changed(root)
        write_evidence(
            recipe_id=RECIPE_ID,
            scenario_id=scenario_id,
            runtime=runtime,
            variant=provider,
            prompt=prompt,
            result=result,
            changed=changed,
            root=root,
        )

        soft_ok = False
        if result.get("timed_out"):
            required_ok = all(
                _glob_exists(root, required)
                for required in meta.get("required_path_globs", [])
            )
            content_ok = (
                all(
                    (root / rule["path"]).is_file()
                    for rule in meta.get("required_content", [])
                )
                if meta.get("required_content")
                else False
            )
            soft_ok = (bool(meta.get("required_path_globs")) and required_ok) or content_ok

        if not soft_ok:
            self.assertEqual(
                result["returncode"],
                0,
                msg=(
                    f"{label} failed rc={result.get('returncode')} "
                    f"timed_out={result.get('timed_out')}\n"
                    f"stderr={result.get('stderr')}\n"
                    f"stdout_tail={(result.get('stdout') or '')[-2000:]}\n"
                    f"cmd={result.get('cmd')}\n"
                    f"changed={changed}"
                ),
            )

        forbidden = meta.get("forbidden_path_globs", [])
        for path in changed:
            self.assertFalse(
                _matches_any(path, forbidden),
                f"{label}: forbidden path modified: {path}",
            )

        for required in meta.get("required_path_globs", []):
            self.assertTrue(
                _glob_exists(root, required),
                f"{label}: missing {required}; changed={changed}",
            )

        for rule in meta.get("required_content", []):
            path = root / rule["path"]
            self.assertTrue(path.is_file(), f"{label}: missing {rule['path']}")
            raw = path.read_text(encoding="utf-8", errors="replace").lower()
            text = raw.replace("`", "")
            needles = [str(n).lower().replace("`", "") for n in rule.get("contains_any", [])]
            self.assertTrue(
                any(n in text for n in needles),
                f"{label}: {rule['path']} missing any of {needles}\n---\n{raw[:2000]}",
            )

        for rule in meta.get("forbidden_content", []):
            path = root / rule["path"]
            if not path.is_file():
                continue
            hits = forbidden_phrase_violations(
                path.read_text(encoding="utf-8", errors="replace"),
                [str(n) for n in rule.get("contains_any", [])],
            )
            if hits:
                self.fail(
                    f"{label}: {rule['path']} must not affirm forbidden content: {hits[0]}"
                )

        for rule in meta.get("forbidden_phrases", []):
            path = root / rule["path"]
            self.assertTrue(path.is_file(), f"{label}: missing {rule['path']}")
            hits = forbidden_phrase_violations(
                path.read_text(encoding="utf-8", errors="replace"),
                [str(p) for p in rule.get("phrases", [])],
            )
            if hits:
                self.fail(
                    f"{label}: affirmative forbidden phrase in {rule['path']}: {hits[0]}"
                )

    def _run_named(self, provider: str, scenario_id: str):
        trials = int(os.environ.get("EVALS_TRIALS", "1"))
        runtimes = _selected_runtimes()
        self.assertTrue(runtimes, "no runtimes selected")
        failures: list[str] = []
        for runtime in runtimes:
            passed = 0
            last_err: Exception | None = None
            for _ in range(trials):
                try:
                    self._run_scenario(provider, scenario_id, runtime)
                    passed += 1
                except AssertionError as exc:
                    last_err = exc
            needed = _n_of_m(passed, trials)
            if passed < needed:
                failures.append(
                    f"{runtime}:{RECIPE_ID}/{_key(provider, scenario_id)} "
                    f"{passed}/{trials} — {last_err}"
                )
        self.assertFalse(failures, msg="; ".join(failures))

    def test_tracker_flow_scenarios(self):
        selected = _selected_scenarios()
        self.assertTrue(selected, "no tracker-flow scenarios selected")
        for provider, scenario_id in selected:
            with self.subTest(scenario=f"{RECIPE_ID}/{_key(provider, scenario_id)}"):
                self._run_named(provider, scenario_id)


if __name__ == "__main__":
    unittest.main()
