"""Shared lightweight runner for single-recipe live eval suites."""

from __future__ import annotations

import os
import subprocess
import tempfile
import unittest
from pathlib import Path

from tests.evals.lib.harness import (
    SUPPORTED_RUNTIMES,
    api_key_present,
    assert_absent_path_globs,
    assert_forbidden_path_globs,
    assert_required_path_globs,
    forbidden_phrase_violations,
    git_paths_changed,
    glob_exists,
    init_git_repo,
    install_root,
    load_scenario,
    materialize_project,
    run_prompt,
    runtime_available,
    write_evidence,
)
from tests.evals.lib.project_fixture import (
    RUNTIME_SKILL_DIRS,
    recipe_version,
    seed_project_files,
    setup_runtime_commands,
    setup_runtime_skills,
)

REPO_ROOT = Path(__file__).resolve().parents[3]
SCENARIOS_ROOT = REPO_ROOT / "tests" / "evals" / "scenarios"


def selected_runtimes() -> list[str]:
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


def selected_scenarios(recipe_id: str, live_scenarios: tuple[str, ...]) -> list[str]:
    raw = os.environ.get("EVALS_SCENARIOS", "")
    if not raw.strip():
        return list(live_scenarios)
    selected: list[str] = []
    for token in raw.split(","):
        token = token.strip()
        if not token:
            continue
        if "/" in token:
            prefix, scenario_id = token.split("/", 1)
            if prefix != recipe_id:
                continue
        else:
            scenario_id = token
        if scenario_id in live_scenarios and scenario_id not in selected:
            selected.append(scenario_id)
    return selected


def run_recipe_scenario(
    testcase: unittest.TestCase,
    *,
    recipe_id: str,
    scenario_id: str,
    runtime: str,
) -> None:
    scenario_dir = SCENARIOS_ROOT / recipe_id / scenario_id
    scenario = load_scenario(scenario_dir)
    meta = scenario.meta
    testcase.assertEqual(scenario.recipe_id, recipe_id)

    tmp = tempfile.TemporaryDirectory()
    testcase.addCleanup(tmp.cleanup)
    root = Path(tmp.name)
    version = recipe_version(REPO_ROOT / "catalog", recipe_id)
    extra = str(meta.get("manifest_extra", ""))
    materialize_project(root, recipe_id, version, extra=extra)
    seed_project_files(root)
    setup_runtime_skills(
        root, runtime, recipe_id, catalog_root=REPO_ROOT / "catalog"
    )
    # Multi-skill recipes (e.g. playwright-ui-flow) ship more than one SKILL.md;
    # mirror every bundled skill dir into the runtime discovery path.
    skills_src = REPO_ROOT / "catalog" / "recipes" / recipe_id / "skills"
    rel_skill_dir = RUNTIME_SKILL_DIRS.get(runtime)
    if skills_src.is_dir() and rel_skill_dir:
        import shutil

        for skill_md in sorted(skills_src.glob("*/SKILL.md")):
            dest = root / rel_skill_dir / skill_md.parent.name
            if not dest.exists():
                shutil.copytree(skill_md.parent, dest, dirs_exist_ok=True)
    setup_runtime_commands(
        root, runtime, recipe_id, catalog_root=REPO_ROOT / "catalog"
    )
    readme_src = REPO_ROOT / "catalog" / "recipes" / recipe_id / "README.md"
    if readme_src.is_file():
        import shutil

        readme_dest = root / "ai-specs" / "recipes" / recipe_id / "README.md"
        readme_dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(readme_src, readme_dest)

    init_git_repo(root)
    subprocess.run(["git", "add", "-A"], cwd=root, check=True)
    subprocess.run(["git", "commit", "-qm", "baseline"], cwd=root, check=True)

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

    label = f"{runtime}/{recipe_id}/{scenario_id}"
    changed = git_paths_changed(root)
    write_evidence(
        recipe_id=recipe_id,
        scenario_id=scenario_id,
        runtime=runtime,
        variant="",
        prompt=prompt,
        result=result,
        changed=changed,
        root=root,
    )

    soft_ok = False
    if result.get("timed_out"):
        required_ok = all(
            glob_exists(root, required)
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
        testcase.assertEqual(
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

    assert_forbidden_path_globs(changed, meta.get("forbidden_path_globs", []), label=label)
    assert_required_path_globs(root, meta.get("required_path_globs", []), changed, label=label)
    assert_absent_path_globs(root, meta.get("required_absent_path_globs", []), label=label)

    for rule in meta.get("required_content", []):
        path = root / rule["path"]
        testcase.assertTrue(path.is_file(), f"{label}: missing {rule['path']}")
        raw = path.read_text(encoding="utf-8", errors="replace").lower()
        text = raw.replace("`", "")
        needles = [str(n).lower().replace("`", "") for n in rule.get("contains_any", [])]
        testcase.assertTrue(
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
            testcase.fail(
                f"{label}: {rule['path']} must not affirm forbidden content: {hits[0]}"
            )

    for rule in meta.get("forbidden_phrases", []):
        path = root / rule["path"]
        testcase.assertTrue(path.is_file(), f"{label}: missing {rule['path']}")
        hits = forbidden_phrase_violations(
            path.read_text(encoding="utf-8", errors="replace"),
            [str(p) for p in rule.get("phrases", [])],
        )
        if hits:
            testcase.fail(
                f"{label}: affirmative forbidden phrase in {rule['path']}: {hits[0]}"
            )


def run_named_scenario(
    testcase: unittest.TestCase,
    *,
    recipe_id: str,
    scenario_id: str,
) -> None:
    trials = int(os.environ.get("EVALS_TRIALS", "1"))
    runtimes = selected_runtimes()
    testcase.assertTrue(runtimes, "no runtimes selected")
    failures: list[str] = []
    for runtime in runtimes:
        passed = 0
        last_err: Exception | None = None
        for _ in range(trials):
            try:
                run_recipe_scenario(
                    testcase,
                    recipe_id=recipe_id,
                    scenario_id=scenario_id,
                    runtime=runtime,
                )
                passed += 1
            except AssertionError as exc:
                last_err = exc
        needed = trials if trials == 1 else max(2, (trials * 2) // 3)
        if passed < needed:
            failures.append(f"{runtime}:{recipe_id}/{scenario_id} {passed}/{trials} — {last_err}")
    testcase.assertFalse(failures, msg="; ".join(failures))
