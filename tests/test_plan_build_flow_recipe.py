"""Black-box plan-build-flow recipe tests: every behavioral test drives ``bin/ai-specs``.

No test may import ``lib/_internal`` modules. Assertions preserve the original
contract intents (schema validation, declared config/hooks/brief tables,
materialization of skill + doc, config resolution into the rendered brief, and
golden skill/README/catalog content) through the CLI process boundary:

- Recipe schema validity and declared primitives are observable via
  ``recipe add`` (validation + exact id + "The next sync will materialize:"
  plan) and via ``tomllib`` reads of the catalog recipe.toml.
- Materialization and config handling are observable via ``sync``: the
  bundled skill lands under the per-project CLI cache, the README doc under
  ``ai-specs/recipes/plan-build-flow/``, and the rendered AGENTS.md brief
  resolves ``{config.artifact_store_default}`` while rejecting values outside
  the declared enum.
- Golden content checks read the recipe surfaces directly (read-only).
"""
from __future__ import annotations

import re
import sys
import tempfile
import tomllib
import unittest
from pathlib import Path
from typing import TYPE_CHECKING

sys.path.insert(0, str(Path(__file__).resolve().parent))
from _blackbox import cache_project_dir, invoke, isolated_home  # noqa: E402

ROOT = Path(__file__).resolve().parents[1]
CATALOG = ROOT / "catalog" / "recipes"
RECIPE_DIR = CATALOG / "plan-build-flow"
RECIPE_ID = "plan-build-flow"

FORBIDDEN_TERMS = ("sdd", "spec-driven")
FORBIDDEN_SLASH = ("/plan", "/build")
STORE_ENUM = ["openspec", "engram", "both"]


def _make_home(base: Path) -> Path:
    """Isolated CLI install root.

    ``lib/`` is not installed: ``recipe add``/``sync`` are the native binary,
    which derives its cache and catalog roots from this home.
    """
    home = isolated_home(base)
    (home / "lib").unlink(missing_ok=True)
    return home


def _make_manifest(root: Path, name: str = "fixture") -> None:
    """Minimal initialized project (manifest + harness dirs) in temp."""
    (root / "ai-specs" / "skills").mkdir(parents=True, exist_ok=True)
    (root / "ai-specs" / "commands").mkdir(parents=True, exist_ok=True)
    (root / "ai-specs" / "ai-specs.toml").write_text(
        f"[project]\nname = {name!r}\n\n[agents]\nenabled = ['claude']\n"
    )


def _recipe_toml() -> dict:
    return tomllib.loads((CATALOG / RECIPE_ID / "recipe.toml").read_text())


def _version_of(recipe_id: str) -> str:
    text = (CATALOG / recipe_id / "recipe.toml").read_text()
    match = re.search(r'^\s*version\s*=\s*"([^"]+)"', text, re.MULTILINE)
    assert match, f"could not find version in {recipe_id}/recipe.toml"
    return match.group(1)


def _recipe_version() -> str:
    return _version_of(RECIPE_ID)


def _without_store_config_table(raw: str) -> str:
    """Remove exactly the store table, leaving all other recipe prose guarded."""
    pattern = r"(?ms)^\[config\.artifact_store_default\]\n.*?(?=^\[|\Z)"
    stripped, count = re.subn(pattern, "", raw, count=1)
    assert count == 1, "store config table must be present exactly once"
    return stripped


def _without_delivery_contracts_section(raw: str) -> str:
    """Remove exactly one README section through the next same-level heading."""
    pattern = r"(?ms)^## Delivery contracts\n.*?(?=^## |\Z)"
    stripped, count = re.subn(pattern, "", raw, count=1)
    assert count == 1, "README delivery contracts section must be present exactly once"
    return stripped


def _skill_section(heading: str, level: int = 3) -> str:
    """One SKILL.md section body, whitespace-normalized, up to the next heading."""
    skill = (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text()
    marker = "#" * level
    pattern = rf"(?ms)^{marker} {re.escape(heading)}\n(.*?)(?=^#{{1,{level}}} |\Z)"
    match = re.search(pattern, skill)
    assert match, f"missing skill section {marker} {heading}"
    return " ".join(match.group(1).split())


# The mixin is always combined with unittest.TestCase by its only user, so the
# type checker needs that base while the runtime keeps plain object (no MRO or
# collection change).
if TYPE_CHECKING:
    _FixtureBase = unittest.TestCase
else:
    _FixtureBase = object


def _recipe_surface_text(recipe_dir: Path) -> str:
    recipe = _without_store_config_table((recipe_dir / "recipe.toml").read_text())
    readme = _without_delivery_contracts_section((recipe_dir / "README.md").read_text())
    skill = (recipe_dir / "skills" / RECIPE_ID / "SKILL.md").read_text()
    return "\n".join((recipe, readme, skill)).lower()


class _CliFixtureMixin(_FixtureBase):
    """One shared isolated cli_home and temp project per test command sequence."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="ai-specs-planbuild-")
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.home = _make_home(self.base)
        self.root = self.base / "proj"
        _make_manifest(self.root)

    def recipe_add(self, recipe_id: str):
        result = invoke(self.root, "recipe", "add", recipe_id, cli_home=self.home)
        self.assertEqual(
            result.returncode, 0,
            f"recipe add {recipe_id} failed: {result.stdout}{result.stderr}",
        )
        return result

    def sync(self):
        return invoke(self.root, "sync", cli_home=self.home)

    def sync_ok(self):
        result = self.sync()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        return result

    def set_config(self, old: str, new: str) -> None:
        """Override a recipe default written by `recipe add` in the manifest."""
        manifest = self.root / "ai-specs" / "ai-specs.toml"
        manifest.write_text(manifest.read_text().replace(old, new))

    def agents_md(self) -> str:
        return (self.root / "AGENTS.md").read_text()

    def cache(self) -> Path:
        return cache_project_dir(self.root, self.home)

    def recipe_readme_path(self) -> Path:
        """The project path sync used to copy the recipe doc to; CLI-served now."""
        return self.root / "ai-specs" / "recipes" / RECIPE_ID / "README.md"

    def materialized_skill(self) -> Path:
        return self.cache() / ".recipe" / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md"


class PlanBuildFlowRecipeTests(_CliFixtureMixin, unittest.TestCase):
    def test_recipe_materializes_skill_only(self):
        """Recipe validates, declares zero commands and one bundled skill, and
        sync materializes only that skill — never plan/build/archive commands."""
        result = self.recipe_add(RECIPE_ID)
        raw = _recipe_toml()
        self.assertEqual(raw["recipe"]["id"], RECIPE_ID)
        self.assertNotIn("commands", raw["provides"])
        skill_ids = [(s["id"], s["source"]) for s in raw["provides"]["skills"]]
        self.assertIn(("plan-build-flow", "bundled"), skill_ids)
        self.assertIn("- skills: plan-build-flow", result.stdout)
        self.assertNotIn("- commands:", result.stdout)

        self.sync_ok()
        skill = self.materialized_skill()
        self.assertTrue(skill.is_file(), f"missing materialized skill at {skill}")
        for forbidden in ("plan.md", "build.md", "archive.md"):
            self.assertFalse(
                (self.cache() / "commands" / forbidden).exists(),
                f"unexpected command {forbidden}",
            )
            self.assertFalse(
                (self.root / "ai-specs" / "commands" / forbidden).exists(),
                f"unexpected command {forbidden}",
            )

    def test_recipe_declares_exact_store_schema_and_hook_pair(self):
        """`recipe add` validates the schema; the declared config schema is
        the artifact_store_default field and the execution mode, and the only
        hook is the on-sync validate-config pair (read from the catalog
        declaration)."""
        self.recipe_add(RECIPE_ID)
        raw = _recipe_toml()
        fields = raw["config"]
        self.assertEqual(list(fields), ["artifact_store_default", "mode"])
        field = fields["artifact_store_default"]
        self.assertFalse(field["required"])
        self.assertEqual(field["type"], "string")
        self.assertEqual(field["default"], "openspec")
        self.assertEqual(field["enum"], STORE_ENUM)
        self.assertTrue(field["help_text"].strip())
        hook_pairs = [(h["event"], h["action"]) for h in raw["hooks"]]
        self.assertEqual(hook_pairs, [("on-sync", "validate-config")])

        raw_text = (CATALOG / RECIPE_ID / "recipe.toml").read_text()
        self.assertEqual(raw_text.count("[config.artifact_store_default]"), 1)
        self.assertIn('enum = ["openspec", "engram", "both"]', raw_text)

    def test_recipe_declares_the_execution_mode_as_config(self):
        """S13: the artifact-derived execution mode is declared config, not a
        key the manifest merge can only report as unknown."""
        self.recipe_add(RECIPE_ID)
        field = _recipe_toml()["config"]["mode"]
        self.assertFalse(field["required"])
        self.assertEqual(field["type"], "string")
        self.assertEqual(field["enum"], ["auto", "odd", "openspec"])
        self.assertNotIn("default", field)
        self.assertTrue(field["help_text"].strip())
        raw_text = (CATALOG / RECIPE_ID / "recipe.toml").read_text()
        self.assertEqual(raw_text.count("[config.mode]"), 1)

    def test_brief_and_catalog_readme_vocabulary_clean(self):
        """Brief workflow rules and the recipe's catalog README carry no
        forbidden vocabulary (SDD/spec-driven terms)."""
        rules = _recipe_toml()["provides"]["brief"]["workflow_rules"]
        fragments = "\n".join(rules).lower()
        for term in FORBIDDEN_TERMS:
            self.assertNotIn(term, fragments)
        for slash in FORBIDDEN_SLASH:
            self.assertNotIn(slash, fragments)

        # The README stays in the CLI's catalog, so the checked bytes are the
        # catalog source, not a project copy.
        readme = (CATALOG / RECIPE_ID / "README.md").read_text()
        for term in FORBIDDEN_TERMS:
            self.assertNotIn(term, _without_delivery_contracts_section(readme).lower())
        self.recipe_add(RECIPE_ID)
        self.sync_ok()
        self.assertFalse(self.recipe_readme_path().exists(),
                         "the recipe doc is never materialized into the project")

    def test_store_defaults_override_and_enum_rejection(self):
        """The store config resolves into the rendered brief: the manifest
        default renders `openspec`, an override renders the overridden value,
        and a value outside the declared enum fails sync naming the field."""
        self.recipe_add(RECIPE_ID)
        self.sync_ok()
        self.assertIn("`openspec`", self.agents_md())

        self.set_config('artifact_store_default = "openspec"', "artifact_store_default = 'both'")
        self.sync_ok()
        content = self.agents_md()
        self.assertIn("`both`", content)
        self.assertNotIn("`openspec`", content)

        self.set_config("artifact_store_default = 'both'", "artifact_store_default = 'vault'")
        failed = self.sync()
        self.assertNotEqual(
            failed.returncode, 0,
            "a value outside the declared enum must be rejected",
        )
        self.assertIn("artifact_store_default", failed.stdout + failed.stderr)

    def test_materialization_renders_manifest_store_override_into_agents(self):
        self.recipe_add(RECIPE_ID)
        self.set_config('artifact_store_default = "openspec"', "artifact_store_default = 'both'")
        self.sync_ok()
        content = self.agents_md()
        self.assertIn("Default artifact store", content)
        self.assertIn("`both`", content)
        self.assertNotIn("{config.artifact_store_default}", content)
        self.assertLess(
            content.index("Classify each substantial change"),
            content.index("Default artifact store"),
        )

    def test_materialization_renders_default_store_into_agents(self):
        self.recipe_add(RECIPE_ID)
        self.sync_ok()
        content = self.agents_md()
        self.assertIn("`openspec`", content)
        self.assertNotIn("{config.artifact_store_default}", content)

    def test_validate_config_hook_accepts_each_store_enum(self):
        """The on-sync validate-config hook accepts every declared enum value:
        each store choice syncs cleanly in a fresh project sequence."""
        for value in STORE_ENUM:
            with self.subTest(value=value):
                tmp = tempfile.TemporaryDirectory()
                self.addCleanup(tmp.cleanup)
                base = Path(tmp.name)
                home = _make_home(base)
                root = base / "proj"
                _make_manifest(root)
                added = invoke(root, "recipe", "add", RECIPE_ID, cli_home=home)
                self.assertEqual(added.returncode, 0, added.stdout + added.stderr)
                if value != "openspec":
                    manifest = root / "ai-specs" / "ai-specs.toml"
                    manifest.write_text(manifest.read_text().replace(
                        'artifact_store_default = "openspec"',
                        f'artifact_store_default = "{value}"',
                    ))
                synced = invoke(root, "sync", cli_home=home)
                self.assertEqual(
                    synced.returncode, 0,
                    f"validate-config must accept {value}: {synced.stdout}{synced.stderr}",
                )

    def test_materialization_preserves_cross_repo_guidance(self):
        """The topology guidance lives in the catalog README (CLI-served) and
        in the bundled skill sync materializes."""
        self.recipe_add(RECIPE_ID)
        self.sync_ok()
        generated_readme = (CATALOG / RECIPE_ID / "README.md").read_text().lower()
        generated_skill = self.materialized_skill().read_text().lower()
        for text in (generated_readme, generated_skill):
            self.assertIn("topology", text)
            self.assertIn("central", text)
            self.assertIn("superproject", text)
            self.assertIn("standalone", text)
            self.assertIn("fail-safe", text)
        self.assertIn("openspec/changes", generated_skill)
        self.assertIn("no duplication", generated_skill)
        self.assertIn("orchestration", generated_skill)

    def test_classic_sdd_commands_unchanged(self):
        """Sync must not touch pre-existing legacy commands or skills."""
        commands = self.root / "ai-specs" / "commands"
        legacy = commands / "legacy-sdd-cmd.md"
        legacy.write_text("# Legacy\n")
        (self.root / "ai-specs" / "skills" / "legacy-sdd-skill").mkdir()
        (self.root / "ai-specs" / "skills" / "legacy-sdd-skill" / "SKILL.md").write_text(
            "---\nname: legacy\n---\n"
        )
        before = legacy.read_text()
        self.recipe_add(RECIPE_ID)
        self.sync_ok()
        self.assertEqual(legacy.read_text(), before)


class PlanBuildFlowGoldenContentTests(unittest.TestCase):
    """Golden content checks over the recipe's own catalog surfaces (read-only)."""

    def test_recipe_brief_rules_preserve_store_and_add_phase_guidance(self):
        rules = _recipe_toml()["provides"]["brief"]["workflow_rules"]
        self.assertEqual(len(rules), 11)
        self.assertEqual(
            rules[:5],
            [
                "Classify each substantial change from the artifacts it carries instead of from a declared or requested depth, in openspec mode only: no plan is `none`, a plan alone (a tasks-only change) is `light`, a plan plus a delta is `standard`, and a delta with no plan is allowed; nothing declares a depth, no tier has artifact minima, and `full` does not exist. In odd mode there is no tier: ODD owns the plan and the small/large judgment, and ai-specs grades only the spec artifacts (`odd/changes/<change>/specs`, `odd/specs`) and the objective refutations.",
                "In openspec mode, direct implementation requests without a change folder need no plan when the change stays `none` or carries only a delta, and approval verbs never skip the plan a `light` or `standard` change needs; in odd mode no plan is required, parsed or graded by ai-specs.",
                "In openspec mode, do not open a PR until the change's plan parses (`## Specs` and `## Tasks`, plus `## Log` with `L1` from `standard` up), until the delivery evidence the guardian grades — the plan and the delta — is contributed by the change's own diff, and until that evidence is committed; `proposal.md` and `design.md` are optional and honoured when present, and a `standard` change whose plan has no `## Verification` section is blocked until a dedicated `verify-report.md` exists. In odd mode, do not open a PR until the change's deltas are promoted and archived and the objective refutations pass; the plan's shape and verification belong to ODD.",
                "After authorization, implement and validate in the change worktree when isolated worktrees are enabled.",
                "In openspec mode, before merge on the review branch: run the evidence the plan's `## Verification` records as one row per declared `S#`, graded from `standard` up and advisory for `light` (a `standard` plan with no `## Verification` section still blocks asking for a dedicated `verify-report.md`, while `proposal.md` and `design.md` stay optional; ODD never needs `verify-report.md`), then promote canonical specs so every delta under specs/<domain>/spec.md is composed into openspec/specs/<domain>/spec.md (the promoter is the only writer and the guardian only validates), then pass the pre-archive guardian, then archive the change folder at openspec/changes/archive/YYYY-MM-DD-<slug>/ using a valid ISO calendar date, then run the pre-merge guardian again; an unpromoted or unresolved delta blocks a `standard` change, exact undated archive/<slug>/ is legacy fallback only, ambiguity and malformed or near-match candidates block, and archive is never deferred until after merge. In odd mode, archive before the pull request: `ai-specs changes finish --root .` promotes each delta into `odd/specs/`, verifies its parity while the delta still exists, archives the change folder at `odd/changes/archive/YYYY-MM-DD-<slug>/` and grades the branch, so the merge owes no later step and no rule reads the archive manifest.",
            ],
        )
        self.assertIn("{config.artifact_store_default}", rules[5])
        self.assertEqual(rules[5].count("{config.artifact_store_default}"), 1)
        self.assertIn("topology", rules[6].lower())
        self.assertIn("superproject", rules[6].lower())
        self.assertIn("in odd mode", rules[7])
        self.assertIn("in openspec mode", rules[7])
        self.assertIn("gates premerge", rules[8])
        self.assertIn("coherence assertion", rules[8])
        self.assertIn("session-level preflight", rules[9])
        self.assertIn("artifact-derived plan", rules[10])

    def test_skill_documents_minima_explore_and_staged_verify_modes(self):
        skill = (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text().lower()
        for marker in (
            "proposal.md", "explore.md", "multi-approach", "unknown surface",
            "advisory", "enforcement", "required", "verify-report.md",
            "pre-archive", "ready_for_archive: true", "grandfather",
        ):
            self.assertIn(marker, skill)

    def test_readme_and_catalog_pin_recipe_1_8_0(self):
        readme = (CATALOG / RECIPE_ID / "README.md").read_text()
        catalog = (ROOT / "docs" / "recipes-catalog.md").read_text()
        self.assertIn('version = "1.8.0"', readme)
        self.assertIn('version = "1.8.0"', catalog)
        changelog = (ROOT / "CHANGELOG.md").read_text()
        unreleased = changelog.split("## [0.21.0]", 1)[0]
        self.assertIn("1.7.0` → `1.8.0", unreleased)
        self.assertIn("1.6.0` → `1.7.0", unreleased)
        self.assertIn("1.5.0` → `1.6.0", unreleased)

    def test_skill_states_depth_as_a_coherence_assertion_not_a_conflict(self):
        """Retired: the requested-vs-signal depth conflict and the question it
        forced. The current rule: `Depth:`/`--tier` is a coherence assertion that
        blocks when it contradicts the derived tier, and no conflict machinery
        is left to ask about."""
        skill = (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text()
        skill_normalized = " ".join(skill.lower().split())
        for phrase in (
            "coherence assertions, never a choice",
            "a value that contradicts the artifacts blocks",
            "naming the derived tier and both exits",
            "keep the line only when it matches, and drop it freely",
        ):
            with self.subTest(phrase=phrase):
                self.assertIn(phrase, skill_normalized)

        readme = (CATALOG / RECIPE_ID / "README.md").read_text()
        combined = skill_normalized + " " + " ".join(readme.lower().split())
        for phrase in (
            "the tier is derived from the artifacts of the change",
            "add a specs/ delta to reach standard, or drop the declaration",
            "no signal tier to compare and no depth conflict to ask about",
        ):
            with self.subTest(phrase=phrase):
                self.assertIn(phrase, combined)
        for retired in (
            "requested depth:",
            "signal depth:",
            "decided depth:",
            "decision source: user",
        ):
            with self.subTest(retired=retired):
                self.assertNotIn(retired, combined)

    def test_skill_states_the_depth_annotation_migration(self):
        """Retired: a standalone `Depth: full` annotation and its requested/
        signal/decided labels. The current rule: no depth line is declared, and a
        plan still carrying `Depth: full` migrates to `Depth: standard`."""
        skill = (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text()
        self.assertNotRegex(skill, r"(?m)^Depth: ")
        normalized = " ".join(skill.split())
        self.assertIn("rewriting the `Depth:` line to `standard`", normalized)
        readme = " ".join((CATALOG / RECIPE_ID / "README.md").read_text().split())
        self.assertIn("rewriting `Depth: full` to `Depth: standard`", readme)
        self.assertIn(
            "migrate the change to `Depth: standard` (the plan plus at least one `specs/` delta)",
            readme,
        )
        for retired in (
            "Requested depth:",
            "Signal depth:",
            "Decided depth:",
            "Decision source:",
        ):
            with self.subTest(retired=retired):
                self.assertNotIn(retired, skill)
                self.assertNotIn(retired, readme)

    def test_brief_describes_adversarial_depth_conflicts(self):
        rules = list(_recipe_toml()["provides"]["brief"]["workflow_rules"])
        combined = "\n".join(rules).lower()
        self.assertIn("classify each substantial change from the artifacts it carries", combined)
        self.assertIn("nothing declares a depth", combined)
        self.assertIn("no tier has artifact minima", combined)
        self.assertIn("{config.artifact_store_default}", rules[5])
        self.assertEqual(rules[5].count("{config.artifact_store_default}"), 1)

    def test_skill_7_1_names_the_odd_plan_exception(self):
        """S3: §7.1 states that in odd mode the paired plan replaces the folder."""
        section = _skill_section("7.1 Change folder required")
        self.assertIn("Exception — `odd` mode (Section 4.1)", section)
        self.assertIn("`odd/tasks/<change>.md`", section)

    def test_skill_7_1_declares_nothing_for_a_change_that_owes_no_plan(self):
        """S9: §7.1 names no declaration verb; the tier is inferred from artifacts."""
        section = _skill_section("7.1 Change folder required")
        self.assertIn("Nothing declares the tier", section)
        self.assertIn("ai-specs changes workstream", section)
        self.assertNotIn("changes start", section)

    def test_skill_4_1_names_odd_layout_and_mode_key(self):
        """S1, S4, S6: §4.1 names the mode key and the odd artifact layout."""
        section = _skill_section("4.1 Companion mode (ODD owns the change)", level=2)
        for marker in (
            "[recipes.plan-build-flow.config] mode",
            "`odd/tasks/<change>.md`",
            "`odd/changes/",
            "`odd/specs/",
        ):
            with self.subTest(marker=marker):
                self.assertIn(marker, section)

    def test_skill_7_2_pr_gate_accepts_the_odd_plan(self):
        """S3, S6: §7.2 item 1 is satisfied by the odd plan, plus the delta."""
        section = _skill_section("7.2 PR creation gate (hard stop)")
        self.assertIn("In `odd` mode (Section 4.1)", section)
        self.assertIn("`odd/tasks/<change>.md`", section)
        self.assertIn("`odd/changes/<change>/`", section)

    def test_skill_and_readme_enumerate_the_six_high_risk_items(self):
        """S18: `Risk: item N` is answerable because 1..6 are named where it is demanded."""
        skill = _skill_section("Refutations of a `none` change")
        readme = " ".join((CATALOG / RECIPE_ID / "README.md").read_text().split())
        for surface, text in (("SKILL", skill), ("README", readme)):
            for marker in (
                "1 data or irreversible effects that cannot be rebuilt",
                "2 security",
                "3 contracts others already consume",
                "4 concurrency",
                "5 delivery or environment",
                "6 no test would catch a regression",
            ):
                with self.subTest(surface=surface, marker=marker):
                    self.assertIn(marker, text)
            # The author of the change records the trailer; picking the item is
            # part of the evidence, never a permission the user must grant.
            with self.subTest(surface=surface, rule="ownership"):
                self.assertIn("The change's author records the trailer", text)
                self.assertIn("never a permission the user has to grant", text)

    def test_skill_has_ambient_auto_invoke(self):
        skill = CATALOG / RECIPE_ID / "skills" / "plan-build-flow" / "SKILL.md"
        text = skill.read_text()
        self.assertIn("auto_invoke:", text)
        self.assertIn("substantial", text.lower())
        self.assertNotIn("/plan", text.split("auto_invoke")[0])  # frontmatter ok

    def test_recipe_surface_excludes_session_controls_and_removed_contract(self):
        """S13 plus the retired session controls: `mode` is the only
        mode-shaped config key, no review-budget session control survives, and
        §7.5 is the pull-request CI layer, not the retired review workload
        budget."""
        raw = _recipe_toml()
        schema_keys = set(raw["config"])
        self.assertNotIn("chained_" + "pr_default", schema_keys)
        # The artifact-derived execution mode is declared config (S13); every
        # other mode-shaped session control stays out of the schema.
        self.assertEqual(
            {key for key in schema_keys if "mode" in key.lower()}, {"mode"}
        )

        surface = _recipe_surface_text(CATALOG / RECIPE_ID)
        removed_root = "bud" + "get"
        removed_key = "review_" + removed_root
        # The generic phrase "review budget" is intentionally present as a
        # preflight field (see test_preflight_and_presentation_contracts_are_composed);
        # only the retired review-budget session-control marker must be absent, below.
        self.assertNotIn(removed_key, surface)
        skill = (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text()
        # §7.5 used to name the CI layer; that layer was retired (no pull-request
        # gate in CI), so the section now states the grade is local. The retired
        # review-workload budget is what must stay gone, as a section and as a warning.
        self.assertRegex(skill, r"(?im)^#{1,6}\s*7\.5\s+No layer above the agent\b")
        # The section must SAY there is no CI gate, not merely omit the file.
        self.assertIn("There is no third layer in CI", " ".join(skill.split()))
        self.assertNotRegex(skill, r"(?im)^#{1,6}\s*Review workload budget\b")
        self.assertNotRegex(skill, r"(?im)^\s*WARN:\s*review budget\b")
        catalog_section = (ROOT / "docs" / "recipes-catalog.md").read_text().lower()
        # The ODD mode signal names the state directory itself; every other
        # external-product mention stays forbidden on the recipe surface.
        allowed = surface.replace("<git-common-dir>/gentle-ai/", "")
        allowed = allowed.replace("gentle ai state directory", "")
        for term in ("gentle-" + "ai", "gentle-" + "pi"):
            self.assertNotIn(term, allowed)
            self.assertNotIn(term, catalog_section)

    def test_config_help_text_states_persistence_preference(self):
        field = _recipe_toml()["config"]["artifact_store_default"]
        self.assertIn("persistence preference", field["help_text"])
        self.assertIn("readiness", field["help_text"])

    def test_brief_rule_six_states_persistence_preference_and_readiness_invariant(self):
        rules = list(_recipe_toml()["provides"]["brief"]["workflow_rules"])
        rule6 = rules[5]
        self.assertEqual(rule6.count("{config.artifact_store_default}"), 1)
        self.assertIn("persistence preference", rule6)
        self.assertIn("readiness", rule6)
        self.assertIn("file-backed", rule6)
        self.assertIn("never", rule6)

    def test_skill_separates_persistence_from_readiness(self):
        """The store is a persistence preference only: readiness is proven by
        the file-backed plan, there are no per-tier file minima, and the resolved
        store is never consulted for readiness."""
        skill = " ".join(
            (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text().lower().split()
        )
        for phrase in (
            "persistence preference",
            "readiness",
            "file-backed",
            "mirror",
            "memory-only",
            "never replaces",
            "per-tier file minima",
            "never consulted for readiness",
        ):
            with self.subTest(phrase=phrase):
                self.assertIn(phrase, skill)

    def test_readme_delivery_contracts_state_file_backed_readiness(self):
        readme = (CATALOG / RECIPE_ID / "README.md").read_text().lower()
        for phrase in (
            "persistence preference",
            "file-backed",
            "openspec/changes/<slug>/",
            "memory-only",
            "mirror",
        ):
            self.assertIn(phrase, readme)

    def test_catalog_documents_store_preference_and_readiness_invariant(self):
        catalog = (ROOT / "docs" / "recipes-catalog.md").read_text().lower()
        for phrase in (
            "persistence preference",
            "file-backed",
            "openspec/changes/<slug>/",
        ):
            self.assertIn(phrase, catalog)

    def test_version_and_catalog_documentation_use_current_contract(self):
        self.assertEqual(_recipe_version(), "1.8.0")
        readme = (CATALOG / RECIPE_ID / "README.md").read_text()
        catalog = (ROOT / "docs" / "recipes-catalog.md").read_text()
        for text in (readme, catalog):
            self.assertIn("artifact_store_default", text)
            self.assertIn("openspec", text)
            self.assertIn("engram", text)
            self.assertIn("both", text)
            self.assertIn("1.8.0", text)

    def test_promotion_open_spec_archive_and_tracker_closure_are_distinguished(self):
        """W6: Plan Build owns the OpenSpec archive; Tracker owns item closure."""
        # The tracker-gate host alias `archive-close` is retired (change-ledger-v2
        # T10/L6): the checkpoint this README distinguishes is `pre-merge`, and
        # item closure is recorded by `worktree-cleanup` after the merge. The
        # `docs/recipes-catalog.md` half of this assertion travels with W3's
        # surface, which still names the retired alias.
        readme = " ".join((CATALOG / RECIPE_ID / "README.md").read_text().split()).lower()
        self.assertIn("pre-merge", readme)
        self.assertIn("tracker item closure", readme)
        self.assertIn("ai-specs worktree-cleanup", readme)
        self.assertIn("openspec", readme)

    def test_verification_evidence_source_selection_contract_is_documented(self):
        """Retired: success criteria read from verify-report.md, otherwise from
        design.md. The current rule: the plan's `## Verification` section is the
        evidence, verify-report.md is read only when the plan has none, and an
        unparseable section is a blocker rather than a fallback."""
        readme = " ".join((CATALOG / RECIPE_ID / "README.md").read_text().split())
        skill = " ".join(
            (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text().split()
        )

        self.assertIn(
            "The legacy `verify-report.md` is only read when the plan has no `## Verification` section, and in openspec mode a standard change without that section is blocked until a dedicated `verify-report.md` exists.",
            readme,
        )
        for phrase in (
            "The evidence artifact is the plan's `## Verification` section",
            "The report is read only when the plan has no `## Verification` section at all",
            "a present but unparseable section is a blocker, never a fallback",
            "A `standard` change whose plan has no `## Verification` section additionally needs a dedicated `verify-report.md`",
        ):
            with self.subTest(phrase=phrase):
                self.assertIn(phrase, skill)
        # No success-criteria source of its own survives on either surface.
        self.assertNotIn("Success Criteria", readme)
        self.assertNotIn("Success-criteria mapping", readme)

    def test_cross_repo_artifact_scope_recipe_contract(self):
        readme = (CATALOG / RECIPE_ID / "README.md").read_text().lower()
        skill = (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text().lower()
        catalog = (ROOT / "docs" / "recipes-catalog.md").read_text().lower()
        surface = "\n".join((readme, skill, catalog))

        for text in (readme, skill, catalog):
            self.assertIn("topology", text)
            self.assertIn("central", text)
            self.assertIn("superproject", text)
        for text in (skill, catalog):
            self.assertIn("openspec/changes", text)
        self.assertIn("standalone", surface)
        self.assertIn("fail-safe", surface)
        self.assertIn("no duplication", surface)
        self.assertIn("no orchestration", surface)
        for forbidden in ("[sdd]", "decision matrix", "artifact_root", "per-subrepository"):
            self.assertNotIn(forbidden, surface)

        raw = _recipe_toml()
        self.assertEqual(
            [(h["id"], h["event"], h["matcher"], h["blocking"]) for h in raw["provides"]["hooks"]],
            [("plan-build-gate", "pre-tool-use", "Edit|Write|MultiEdit|NotebookEdit", True)],
        )
        self.assertEqual(
            [(h["event"], h["action"]) for h in raw["hooks"]],
            [("on-sync", "validate-config")],
        )

    def test_implementation_brief_references_worktree_flow(self):
        raw = _recipe_toml()
        rules = list(raw["provides"]["brief"]["workflow_rules"])
        combined = "\n".join(rules).lower()
        self.assertIn("worktree", combined)
        self.assertNotIn("/build", combined)
        self.assertNotIn("worktree-flow", raw.get("conflicts_with", []))

    def test_skill_derives_the_tier_from_the_artifacts(self):
        """Retired: a change depth classifier over full/standard/light. The
        current rule: nothing is classified or estimated, the tier is read from
        the artifacts the branch carries, and a delta alone stays light."""
        skill = CATALOG / RECIPE_ID / "skills" / "plan-build-flow" / "SKILL.md"
        text = " ".join(skill.read_text().lower().split())
        for phrase in (
            "the tier is derived from the artifacts",
            "there is nothing to classify and no size to estimate",
            "the tier of a change is read by the cli",
            "a delta with no plan stays light: a delta never forces a plan",
            "odd's task size",
            "no line count forces a split",
            "the plan grammar (`## specs`, `## tasks`)",
            "one `## verification` row per `s#`",
            "promotion parity",
        ):
            with self.subTest(phrase=phrase):
                self.assertIn(phrase, text)
        for retired in ("change depth classifier", "classify change depth", "signal depth"):
            with self.subTest(retired=retired):
                self.assertNotIn(retired, text)

    def test_skill_has_pr_and_archive_gates(self):
        skill = CATALOG / RECIPE_ID / "skills" / "plan-build-flow" / "SKILL.md"
        raw = skill.read_text()
        text = raw.lower()
        self.assertIn("pr creation gate", text)
        self.assertIn("pre-merge archive gate", text)
        self.assertIn("pre-merge merge guardian", text)
        self.assertIn("ai-specs gates premerge", raw)
        self.assertIn("ships with the cli install", text)
        self.assertNotIn("lib/_internal/premerge_guardian.py", text)
        self.assertNotIn("ai-specs/bin/premerge_guardian.py", text)
        self.assertIn("gh pr create", text)
        self.assertIn("before merge", text)
        self.assertIn("--stage pre-archive", text)
        self.assertIn("before moving", text)

    def test_recipe_does_not_stage_premerge_guardian_into_project(self):
        targets = [
            t["target"] for t in _recipe_toml().get("provides", {}).get("templates", [])
        ]
        self.assertNotIn("ai-specs/bin/premerge_guardian.py", targets)
        skill = (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text()
        self.assertIn("ai-specs gates premerge", skill)

    def test_brief_mentions_depth_and_pr_gate(self):
        rules = list(_recipe_toml()["provides"]["brief"]["workflow_rules"])
        combined = "\n".join(rules).lower()
        self.assertIn("classify", combined)
        self.assertIn("tasks-only", combined)
        self.assertIn("do not open a pr", combined)
        self.assertIn("before merge", combined)

    def test_full_tier_removal_collapses_the_phase_machine(self):
        """Retired: the explore -> proposal -> spec/design -> tasks phase machine
        with one host-advertised executor per phase and its malformed/partial
        fallbacks. The current rule: `full` is gone, `Depth: full`/`--tier full`
        blocks with the migration message, and standard and light stay collapsed
        and provider-neutral."""
        skill = (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text()
        normalized = " ".join(skill.lower().split())
        for phrase in (
            "removed: the full tier",
            "the former **full** tier is gone",
            "(`explore -> proposal -> spec/design -> tasks`)",
            "that dispatch is no longer part of this recipe",
            "`depth: full`, or graded with `--tier full`, blocks with the migration message",
            "rewriting the `depth:` line to `standard` and keeping the plan plus its spec delta",
            "standard and light remain collapsed and unchanged",
            "provider-neutral",
        ):
            with self.subTest(phrase=phrase):
                self.assertIn(phrase, normalized)
        for retired in (
            "current phase inline",
            "inline fallback",
            "stop and preserve",
            "incomplete artifact",
            "do not skip phases",
            "tasks waits for both outputs",
        ):
            with self.subTest(retired=retired):
                self.assertNotIn(retired, normalized)

    def test_preflight_and_presentation_contracts_are_composed(self):
        skill = (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text().lower()
        readme = (CATALOG / RECIPE_ID / "README.md").read_text().lower()
        combined = " ".join("\n".join((skill, readme)).split())
        for phrase in (
            "one session-level authority",
            "execution mode",
            "artifact store",
            "review budget",
            "delivery strategy",
            "chain strategy",
            "must never recollect",
            "must never recollect or override them",
            "intent",
            "scope",
            "key decisions",
            "affected areas",
            "risks",
            "open questions",
            "recommendations",
            "accept",
            "adjust",
            "stop",
            "labeled assumptions",
            "unresolved product decisions block",
        ):
            with self.subTest(phrase=phrase):
                self.assertIn(phrase, combined)

    def test_standard_and_light_remain_collapsed(self):
        skill = (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text().lower()
        skill = " ".join(skill.split())
        self.assertIn("standard", skill)
        self.assertIn("light", skill)
        self.assertIn("remain collapsed", skill)
        self.assertNotIn("standard planning runs explore", skill)
        self.assertNotIn("light planning runs explore", skill)

    def test_phase_contract_stays_out_of_recipe_config_and_named_vocabulary(self):
        raw = _recipe_toml()
        self.assertEqual(list(raw["config"]), ["artifact_store_default", "mode"])
        rules = "\n".join(raw["provides"]["brief"]["workflow_rules"])
        surface = _recipe_surface_text(CATALOG / RECIPE_ID)
        for term in ("gentle-ai", "gentle ai"):
            self.assertNotIn(term, rules.lower())
        # Only the ODD mode state directory may name the external product.
        allowed = surface.replace("<git-common-dir>/gentle-ai/", "")
        allowed = allowed.replace("gentle ai state directory", "")
        for term in ("gentle-ai", "gentle ai"):
            self.assertNotIn(term, allowed)

    def test_skill_orders_promotion_before_archive_and_a_guardian(self):
        """The lifecycle order is verify → promote → pre-archive → archive →
        pre-merge guardian; odd mode skips the pre-archive stage."""
        skill = (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md").read_text()
        text = skill.lower()
        for marker in (
            "ai-specs specs promote",
            "promotion helper",
            "pre-archive",
            "archive-tail",
            "pre-merge guardian",
        ):
            with self.subTest(marker=marker):
                self.assertIn(marker, text)

        normalized = " ".join(text.split())
        steps = [
            "1. implement and verify.",
            "4. promote canonical specs.",
            "5. in `openspec` mode, before moving the change folder, run the executable pre-archive gate",
            "6. after the pre-archive gate passes, run archive-tail",
            "7. run the pre-merge guardian",
        ]
        positions = []
        for step in steps:
            with self.subTest(step=step):
                self.assertIn(step, normalized)
            positions.append(normalized.index(step))
        self.assertEqual(positions, sorted(positions), steps)
        self.assertIn("--stage pre-archive", normalized)

    def test_skill_separates_promoter_writes_from_guardian_validation(self):
        skill = (
            (CATALOG / RECIPE_ID / "skills" / RECIPE_ID / "SKILL.md")
            .read_text()
            .lower()
        )
        normalized = " ".join(skill.split())
        self.assertIn("only the promoter writes", normalized)
        self.assertIn("guardian only validates", normalized)
        self.assertIn("read-only", normalized)

    def test_brief_rule_orders_promotion_before_the_pre_archive_guardian(self):
        rules = list(_recipe_toml()["provides"]["brief"]["workflow_rules"])
        gate_rule = " ".join(rules[4].split())
        self.assertIn("promote canonical specs", gate_rule)
        promote_at = gate_rule.index("promote canonical specs")
        pre_archive_at = gate_rule.index("pre-archive guardian")
        archive_at = gate_rule.index("archive the change folder")
        guardian_at = gate_rule.index("pre-merge guardian")
        self.assertLess(promote_at, pre_archive_at)
        self.assertLess(pre_archive_at, archive_at)
        self.assertLess(archive_at, guardian_at)

    def test_readme_and_catalog_document_promotion_roles_and_order(self):
        readme = (CATALOG / RECIPE_ID / "README.md").read_text().lower()
        catalog = (ROOT / "docs" / "recipes-catalog.md").read_text().lower()
        for name, text in (("readme", readme), ("catalog", catalog)):
            normalized = " ".join(text.split())
            with self.subTest(document=name):
                self.assertIn("ai-specs specs promote", normalized)
                self.assertIn("only the promoter writes", normalized)
                self.assertIn("guardian only validates", normalized)
                self.assertLess(
                    normalized.index("promote"), normalized.index("archive-tail")
                )


if __name__ == "__main__":
    unittest.main()
