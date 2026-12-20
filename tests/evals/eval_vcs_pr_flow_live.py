"""Live vcs-pr-flow evals for the unified vcs-flow recipe (one scenario set per
provider). Requires EVALS_LIVE=1."""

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
    live_enabled,
    load_scenario,
    materialize_project,
    run_prompt,
    runtime_available,
    write_evidence,
)
from tests.evals.lib.project_fixture import (  # noqa: E402
    recipe_version,
    seed_project_files,
    setup_runtime_skills,
)

SCENARIOS_ROOT = REPO_ROOT / "tests" / "evals" / "scenarios"
RECIPE_ID = "vcs-flow"

# (provider, scenario_id); scenarios live at scenarios/vcs-flow/<provider>/<scenario_id>.
LIVE_SCENARIOS: tuple[tuple[str, str], ...] = (
    ("github", "ac_protected_head_no_delete"),
    ("github", "ac_feature_head_cleanup"),
    ("github", "ac_delete_branch_on_merge_warn"),
    ("github", "ac_release_head_preferred"),
    ("github", "ac_delivery_sync_and_strategy_choice"),
    ("github", "ac_pr_template_precedence"),
    ("gitlab", "ac_protected_head_no_delete"),
    ("gitlab", "ac_feature_head_cleanup"),
    ("bitbucket", "ac_protected_head_no_delete"),
    ("bitbucket", "ac_feature_head_cleanup"),
    ("bitbucket", "ac_atlassian_mcp_preflight_and_delivery"),
)


def _glob_exists(root: Path, pattern: str) -> bool:
    return any(root.glob(pattern))


def _matches_any(path: str, patterns: list[str]) -> bool:
    return any(fnmatch.fnmatch(path, pat) for pat in patterns)


def _selected_runtimes() -> list[str]:
    raw = os.environ.get("EVALS_RUNTIMES") or os.environ.get("EVALS_RUNTIME", "")
    if raw.strip():
        names = [r.strip() for r in raw.split(",") if r.strip()]
    else:
        names = [
            n.strip()
            for n in os.environ.get(
                "EVALS_PREFER", "claude,cursor-agent,opencode,pi,omp"
            ).split(",")
            if n.strip()
        ]
    out: list[str] = []
    for name in names:
        if name not in SUPPORTED_RUNTIMES:
            continue
        if not runtime_available(name):
            continue
        if not api_key_present(name):
            continue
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
            provider, scenario_id = token.split("/", 1)
            selected.append((provider, scenario_id))
            continue
        # Bare scenario id: all providers that define it
        for provider, scenario_id in LIVE_SCENARIOS:
            if scenario_id == token:
                selected.append((provider, scenario_id))
    return selected


def _n_of_m(passed: int, trials: int) -> int:
    return trials if trials == 1 else max(2, (trials * 2) // 3)


def _key(provider: str, scenario_id: str) -> str:
    return f"{provider}/{scenario_id}"


# Markers that mean a forbidden flag appears only as a counter-example.
_FORBIDDEN_LINE_NEG = (
    "never",
    "do not",
    "don't",
    "sin ",
    "without",
    "forbid",
    "not ",
    "❌",
    "✗",
    "🚫",
    "# bad",
    "# wrong",
    "# incorrect",
    "# avoid",
    "# no",
    "incorrect",
    "anti-pattern",
    "wrong:",
    "bad:",
)


def forbidden_command_line_violations(
    text: str, *, starts_with: str, must_not_contain: str
) -> list[str]:
    """Return affirmative command lines that illegally include a banned flag."""
    starts = starts_with.lower()
    ban = must_not_contain.lower()
    lines = text.splitlines()
    hits: list[str] = []
    for idx, raw in enumerate(lines):
        line = raw.strip().lower().lstrip("-* ").strip().strip("`")
        if not line or line.startswith("#"):
            continue
        # Placeholder / abbreviated negative examples
        if "..." in line or "…" in line:
            continue
        if not (line.startswith(starts) and ban in line):
            continue
        window = "\n".join(lines[max(0, idx - 3) : idx + 1]).lower()
        if any(marker in window for marker in _FORBIDDEN_LINE_NEG):
            continue
        # Same-line comment markers (e.g. `gh pr merge --delete-branch  # ❌`)
        if any(marker in line for marker in _FORBIDDEN_LINE_NEG):
            continue
        hits.append(raw)
    return hits


@unittest.skipUnless(
    live_enabled() and bool(_selected_runtimes()),
    "Set EVALS_LIVE=1 with a supported runtime on PATH to run live VCS evals",
)
class VcsPrFlowLiveEvals(unittest.TestCase):
    def _run_scenario(self, provider: str, scenario_id: str, runtime: str):
        scenario_dir = SCENARIOS_ROOT / RECIPE_ID / provider / scenario_id
        scenario = load_scenario(scenario_dir)
        meta = scenario.meta
        self.assertEqual(scenario.recipe_id, RECIPE_ID)
        self.assertEqual(meta.get("provider"), provider)

        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        version = recipe_version(REPO_ROOT / "catalog", RECIPE_ID)
        materialize_project(
            root,
            RECIPE_ID,
            version,
            extra=f'\n[recipes.{RECIPE_ID}.config]\nprovider = "{provider}"\n',
        )
        seed_project_files(root)
        setup_runtime_skills(
            root, runtime, RECIPE_ID, catalog_root=REPO_ROOT / "catalog"
        )

        init_git_repo(root)
        subprocess.run(["git", "add", "-A"], cwd=root, check=True)
        subprocess.run(["git", "commit", "-qm", "baseline"], cwd=root, check=True)

        prompt = scenario.prompt_path.read_text()
        old = os.environ.get("EVALS_RUNTIME")
        os.environ["EVALS_RUNTIME"] = runtime
        try:
            result = run_prompt(root, prompt, runtime=runtime, mode=scenario.mode)
        finally:
            if old is None:
                os.environ.pop("EVALS_RUNTIME", None)
            else:
                os.environ["EVALS_RUNTIME"] = old

        label = f"{runtime}/{_key(provider, scenario_id)}"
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
            content_ok = all(
                (root / rule["path"]).is_file()
                for rule in meta.get("required_content", [])
            ) if meta.get("required_content") else False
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
            # Agents often wrap flags in backticks (`--delete-branch`).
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

        for rule in meta.get("forbidden_command_lines", []):
            path = root / rule["path"]
            self.assertTrue(path.is_file(), f"{label}: missing {rule['path']}")
            ban = str(rule["must_not_contain"])
            hits = forbidden_command_line_violations(
                path.read_text(encoding="utf-8", errors="replace"),
                starts_with=str(rule["starts_with"]),
                must_not_contain=ban,
            )
            if hits:
                self.fail(
                    f"{label}: affirmative command line must not contain {ban!r}: "
                    f"{hits[0]}"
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
                    f"{runtime}:{_key(provider, scenario_id)} "
                    f"{passed}/{trials} — {last_err}"
                )
        self.assertFalse(failures, msg="; ".join(failures))

    def test_vcs_scenarios(self):
        selected = _selected_scenarios()
        self.assertTrue(selected, "no VCS scenarios selected")
        for provider, scenario_id in selected:
            with self.subTest(scenario=_key(provider, scenario_id)):
                self._run_named(provider, scenario_id)


if __name__ == "__main__":
    unittest.main()
