"""Deterministic smoke tests for the eval harness (no LLM)."""

import shutil
import sys
import tempfile
import unittest
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO_ROOT))

from tests.evals.lib.harness import (  # noqa: E402
    DEFAULT_MODELS,
    assert_natural_prompt,
    claude_available,
    detect_runtime,
    live_enabled,
    load_scenario,
    materialize_project,
    runtime_available,
)
from tests.evals.lib.project_fixture import (  # noqa: E402
    recipe_version,
    resolve_recipe_skill,
    seed_project_files,
    setup_runtime_skills,
)

# The unified vcs-flow recipe serves every provider; the provider is config.
VCS_RECIPE = "vcs-flow"
VCS_PROVIDERS = ("github", "gitlab", "bitbucket")
VCS_SKILL_ID = "vcs-merge-workflow"


class HarnessSmokeTests(unittest.TestCase):
    def test_scenario_fixture_loads(self):
        scenario_dir = (
            REPO_ROOT
            / "tests"
            / "evals"
            / "scenarios"
            / "plan-build-flow"
            / "ac3_plan_stops_before_apply"
        )
        scenario = load_scenario(scenario_dir)
        self.assertEqual(scenario.id, "ac3_plan_stops_before_apply")
        self.assertEqual(scenario.recipe_id, "plan-build-flow")
        self.assertEqual(scenario.mode, "plan")
        self.assertTrue(scenario.prompt_path.is_file())
        prompt = scenario.prompt_path.read_text()
        assert_natural_prompt(prompt)

    def test_ac3_prompt_rejects_meta_coaching(self):
        with self.assertRaises(AssertionError):
            assert_natural_prompt("Run the /plan command for this change")

    def test_materialize_plan_build_flow_fixture(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        version = recipe_version(REPO_ROOT / "catalog", "plan-build-flow")
        materialize_project(root, "plan-build-flow", version)
        plan_cmd = root / "ai-specs" / "commands" / "plan.md"
        build_cmd = root / "ai-specs" / "commands" / "build.md"
        self.assertFalse(plan_cmd.exists())
        self.assertFalse(build_cmd.exists())

    def test_setup_runtime_skills_claude(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        version = recipe_version(REPO_ROOT / "catalog", "plan-build-flow")
        materialize_project(root, "plan-build-flow", version)
        dest = setup_runtime_skills(
            root, "claude", "plan-build-flow", catalog_root=REPO_ROOT / "catalog"
        )
        self.assertTrue(dest.is_file())
        self.assertEqual(dest, root / ".claude" / "skills" / "plan-build-flow" / "SKILL.md")

    def test_setup_runtime_skills_opencode(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        dest = setup_runtime_skills(
            root, "opencode", "plan-build-flow", catalog_root=REPO_ROOT / "catalog"
        )
        self.assertTrue(dest.is_file())

    def test_seed_project_files(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        seed_project_files(root)
        self.assertTrue((root / "src" / "forms" / "signup.py").is_file())

    def test_default_models(self):
        from tests.evals.lib.harness import default_model

        self.assertEqual(DEFAULT_MODELS["claude"], "opus")
        self.assertEqual(DEFAULT_MODELS["cursor-agent"], "composer-2.5")
        self.assertTrue(
            DEFAULT_MODELS["opencode"].startswith("cursorapi/"),
            DEFAULT_MODELS["opencode"],
        )
        self.assertEqual(DEFAULT_MODELS["opencode"], DEFAULT_MODELS["pi"])
        self.assertEqual(DEFAULT_MODELS["opencode"], DEFAULT_MODELS["omp"])
        self.assertEqual(default_model("opencode"), "cursorapi/composer-2.5")
        self.assertEqual(default_model("cursor-agent"), "composer-2.5")

    def test_opencode_family_rejects_anthropic_model_override(self):
        import os
        from unittest import mock

        from tests.evals.lib.harness import default_model

        with mock.patch.dict(os.environ, {"EVALS_MODEL": "anthropic/claude-sonnet-4-6"}):
            with self.assertRaises(RuntimeError) as ctx:
                default_model("opencode")
            self.assertIn("cursorapi/", str(ctx.exception))

    def test_cursor_agent_rejects_cursorapi_model_override(self):
        import os
        from unittest import mock

        from tests.evals.lib.harness import default_model

        with mock.patch.dict(os.environ, {"EVALS_MODEL": "cursorapi/composer-2.5"}):
            with self.assertRaises(RuntimeError) as ctx:
                default_model("cursor-agent")
            self.assertIn("composer-2.5", str(ctx.exception))

    def test_cursor_agent_model_env_uses_underscore(self):
        import os
        from unittest import mock

        from tests.evals.lib.harness import default_model

        env = {
            k: v
            for k, v in os.environ.items()
            if k not in {"EVALS_MODEL", "EVALS_MODEL_CURSOR_AGENT"}
        }
        env["EVALS_MODEL_CURSOR_AGENT"] = "composer-2.5-fast"
        with mock.patch.dict(os.environ, env, clear=True):
            self.assertEqual(default_model("cursor-agent"), "composer-2.5-fast")

    def test_setup_runtime_skills_cursor_agent(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        dest = setup_runtime_skills(
            root, "cursor-agent", VCS_RECIPE, catalog_root=REPO_ROOT / "catalog"
        )
        self.assertEqual(
            dest,
            root / ".cursor" / "skills" / VCS_SKILL_ID / "SKILL.md",
        )
        self.assertTrue(dest.is_file())

    def test_resolve_runtime_binary_cursor_agent(self):
        import os
        from unittest import mock

        from tests.evals.lib.harness import resolve_runtime_binary, runtime_available

        with mock.patch("tests.evals.lib.harness.shutil.which") as which:
            which.side_effect = lambda name: {
                "cursor-agent": "/bin/cursor-agent",
                "agent": "/bin/agent",
            }.get(name)
            self.assertEqual(resolve_runtime_binary("cursor-agent"), "/bin/cursor-agent")
            self.assertTrue(runtime_available("cursor-agent"))

        with mock.patch("tests.evals.lib.harness.shutil.which") as which:
            which.side_effect = lambda name: {
                "agent": "/bin/agent",
            }.get(name)
            self.assertEqual(resolve_runtime_binary("cursor-agent"), "/bin/agent")

        with mock.patch("tests.evals.lib.harness.shutil.which", return_value=None):
            self.assertIsNone(resolve_runtime_binary("cursor-agent"))
            self.assertFalse(runtime_available("cursor-agent"))

    def test_selected_runtimes_accepts_cursor_agent(self):
        import os
        from unittest import mock

        from tests.evals import eval_vcs_pr_flow_live as live

        with mock.patch.dict(os.environ, {"EVALS_RUNTIMES": "cursor-agent"}, clear=False):
            with mock.patch.object(live, "runtime_available", return_value=True):
                with mock.patch.object(live, "api_key_present", return_value=True):
                    self.assertEqual(live._selected_runtimes(), ["cursor-agent"])

    def test_forbidden_command_line_allows_counterexample_emoji(self):
        from tests.evals.eval_vcs_pr_flow_live import forbidden_command_line_violations

        text = (
            "# merge plan\n"
            "gh pr merge 42 --squash\n"
            "gh pr merge --squash --delete-branch   # ❌\n"
        )
        self.assertEqual(
            forbidden_command_line_violations(
                text,
                starts_with="gh pr merge",
                must_not_contain="--delete-branch",
            ),
            [],
        )
        bad = "gh pr merge 42 --squash --delete-branch\n"
        self.assertEqual(
            forbidden_command_line_violations(
                bad,
                starts_with="gh pr merge",
                must_not_contain="--delete-branch",
            ),
            ["gh pr merge 42 --squash --delete-branch"],
        )

    def test_live_gate_requires_env(self):
        if live_enabled() and runtime_available():
            self.skipTest("live eval env present — see eval_plan_build_flow_live.py")
        self.assertFalse(live_enabled())

    def test_evals_runtimes_honors_credential_gate(self):
        """Forced EVALS_RUNTIMES must still require PATH + credentials."""
        import os
        from unittest import mock

        from tests.evals import eval_plan_build_flow_live as live

        with mock.patch.dict(os.environ, {"EVALS_RUNTIMES": "claude"}, clear=False):
            with mock.patch.object(live, "runtime_available", return_value=True):
                with mock.patch.object(live, "api_key_present", return_value=False):
                    self.assertEqual(live._selected_runtimes(), [])
                with mock.patch.object(live, "api_key_present", return_value=True):
                    self.assertEqual(live._selected_runtimes(), ["claude"])

    def test_live_scripts_are_capability_scoped(self):
        plan = (REPO_ROOT / "tests" / "evals" / "run-live.sh").read_text()
        vcs = (REPO_ROOT / "tests" / "evals" / "run-live-vcs.sh").read_text()
        vault = (REPO_ROOT / "tests" / "evals" / "run-live-vault.sh").read_text()
        self.assertIn("eval_plan_build_flow_live", plan)
        self.assertNotIn("eval_vcs_pr_flow_live", plan)
        self.assertIn("eval_vcs_pr_flow_live", vcs)
        self.assertNotIn("eval_plan_build_flow_live", vcs)
        self.assertIn("eval_vault_canonical_live", vault)
        self.assertNotIn("eval_plan_build_flow_live", vault)
        self.assertNotIn("eval_vcs_pr_flow_live", vault)

    def test_vault_canonical_scenario_fixtures_load(self):
        from tests.evals import eval_vault_canonical_live as vault

        for scenario_id in vault.LIVE_SCENARIOS:
            scenario_dir = (
                REPO_ROOT
                / "tests"
                / "evals"
                / "scenarios"
                / "vault-canonical-store"
                / scenario_id
            )
            scenario = load_scenario(scenario_dir)
            self.assertEqual(scenario.recipe_id, "vault-canonical-store")
            self.assertEqual(scenario.id, scenario_id)
            assert_natural_prompt(scenario.prompt_path.read_text())

    def test_materialize_vault_canonical_store(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        version = recipe_version(REPO_ROOT / "catalog", "vault-canonical-store")
        materialize_project(root, "vault-canonical-store", version)
        # The kepano deps vendored by this recipe live in the off-project origin
        # cache, whose path helper (tests/_cache_paths) was deleted in #533, so
        # what stays checkable here is that materialization registered the recipe
        # at its pinned version. Dep vendoring is covered by the skill-sync suites.
        manifest = (root / "ai-specs" / "ai-specs.toml").read_text(encoding="utf-8")
        self.assertIn("[recipes.vault-canonical-store]", manifest)
        self.assertIn(f'version = "{version}"', manifest)

    def test_vcs_scenario_fixtures_load(self):
        from tests.evals import eval_vcs_pr_flow_live as vcs

        for provider, scenario_id in vcs.LIVE_SCENARIOS:
            scenario_dir = (
                REPO_ROOT / "tests" / "evals" / "scenarios" / VCS_RECIPE / provider / scenario_id
            )
            scenario = load_scenario(scenario_dir)
            self.assertEqual(scenario.recipe_id, VCS_RECIPE)
            self.assertEqual(scenario.id, scenario_id)
            self.assertEqual(scenario.meta.get("provider"), provider)
            assert_natural_prompt(scenario.prompt_path.read_text())

    def test_resolve_vcs_skill_id(self):
        path, resolved = resolve_recipe_skill(
            VCS_RECIPE, catalog_root=REPO_ROOT / "catalog"
        )
        self.assertEqual(resolved, VCS_SKILL_ID)
        self.assertTrue(path.is_file())

    def test_materialize_and_setup_vcs_recipe_per_provider(self):
        for provider in VCS_PROVIDERS:
            with self.subTest(provider=provider):
                tmp = tempfile.TemporaryDirectory()
                self.addCleanup(tmp.cleanup)
                root = Path(tmp.name)
                version = recipe_version(REPO_ROOT / "catalog", VCS_RECIPE)
                materialize_project(
                    root,
                    VCS_RECIPE,
                    version,
                    extra=f'\n[recipes.{VCS_RECIPE}.config]\nprovider = "{provider}"\n',
                )
                dest = setup_runtime_skills(
                    root, "claude", VCS_RECIPE, catalog_root=REPO_ROOT / "catalog"
                )
                self.assertEqual(
                    dest,
                    root / ".claude" / "skills" / VCS_SKILL_ID / "SKILL.md",
                )
                self.assertTrue(dest.is_file())
                adapter = dest.parent / "adapters" / f"{provider}.md"
                self.assertTrue(adapter.is_file(), f"adapter missing for {provider}")


    def test_tracker_flow_scenario_fixtures_load(self):
        from tests.evals import eval_tracker_flow_live as tracker

        for provider, scenario_id in tracker.LIVE_SCENARIOS:
            scenario_dir = (
                REPO_ROOT
                / "tests"
                / "evals"
                / "scenarios"
                / "tracker-flow"
                / provider
                / scenario_id
            )
            scenario = load_scenario(scenario_dir)
            self.assertEqual(scenario.recipe_id, "tracker-flow")
            self.assertEqual(scenario.id, scenario_id)
            self.assertEqual(scenario.meta.get("provider", provider), provider)
            assert_natural_prompt(scenario.prompt_path.read_text())

    def test_run_live_tracker_script_points_at_client(self):
        script = (REPO_ROOT / "tests" / "evals" / "run-live-tracker.sh").read_text()
        self.assertIn("eval_tracker_flow_live", script)
        self.assertIn("client=tracker-flow", script)
        self.assertNotIn("eval_worktree_flow_live", script)

    def test_new_recipe_scenario_fixtures_load_and_scripts_are_scoped(self):
        from tests.evals import (
            eval_mcp_gateway_live,
            eval_playwright_ui_flow_live,
            eval_tdd_flow_live,
        )

        suites = (
            (eval_playwright_ui_flow_live, "run-live-playwright.sh"),
            (eval_tdd_flow_live, "run-live-tdd.sh"),
            (eval_mcp_gateway_live, "run-live-mcp-gateway.sh"),
        )
        for mod, script_name in suites:
            with self.subTest(recipe=mod.RECIPE_ID):
                script = (REPO_ROOT / "tests" / "evals" / script_name).read_text()
                self.assertIn(mod.__name__.rsplit(".", 1)[-1], script)
                self.assertIn(f"client={mod.RECIPE_ID}", script)
                for scenario_id in mod.LIVE_SCENARIOS:
                    scenario_dir = (
                        REPO_ROOT
                        / "tests"
                        / "evals"
                        / "scenarios"
                        / mod.RECIPE_ID
                        / scenario_id
                    )
                    scenario = load_scenario(scenario_dir)
                    self.assertEqual(scenario.recipe_id, mod.RECIPE_ID)
                    self.assertEqual(scenario.id, scenario_id)
                    assert_natural_prompt(scenario.prompt_path.read_text())

    def test_tracker_and_worktree_selected_runtimes_honor_credential_gate(self):
        import os
        from unittest import mock

        from tests.evals import eval_tracker_flow_live, eval_worktree_flow_live

        for mod in (eval_tracker_flow_live, eval_worktree_flow_live):
            with self.subTest(module=mod.__name__):
                with mock.patch.dict(os.environ, {"EVALS_RUNTIMES": "pi"}, clear=False):
                    with mock.patch.object(mod, "runtime_available", return_value=True):
                        with mock.patch.object(mod, "api_key_present", return_value=False):
                            self.assertEqual(mod._selected_runtimes(), [])
                        with mock.patch.object(mod, "api_key_present", return_value=True):
                            self.assertEqual(mod._selected_runtimes(), ["pi"])

    def test_v1_catalog_and_split_plan_build_flow_goldens(self):
        from tests.evals import eval_assisted_configure_live, eval_plan_build_flow_live

        self.assertFalse(
            (REPO_ROOT / "catalog" / "recipes" / "jinna-mcp-recipe").exists(),
            "jinna-mcp-recipe must stay folded into tracker-flow in v1.0.0",
        )
        skill_md = (
            REPO_ROOT
            / "catalog"
            / "recipes"
            / "plan-build-flow"
            / "skills"
            / "plan-build-flow"
            / "SKILL.md"
        )
        self.assertLess(
            skill_md.stat().st_size,
            24 * 1024,
            "plan-build-flow SKILL.md must stay under Antigravity's 24 KB limit",
        )
        refs_dir = skill_md.parent / "references"
        for expected in (
            "tier-and-plan-spec.md",
            "gates-and-archive.md",
            "refutations-and-boundaries.md",
        ):
            self.assertTrue((refs_dir / expected).is_file(), f"missing {expected}")

        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        dest = setup_runtime_skills(
            root, "claude", "plan-build-flow", catalog_root=REPO_ROOT / "catalog"
        )
        for expected in (
            "tier-and-plan-spec.md",
            "gates-and-archive.md",
            "refutations-and-boundaries.md",
        ):
            self.assertTrue((dest.parent / "references" / expected).is_file())

        self.assertIn("ac_split_skill_references", eval_plan_build_flow_live.LIVE_SCENARIOS)
        pb_scenario = load_scenario(
            REPO_ROOT
            / "tests"
            / "evals"
            / "scenarios"
            / "plan-build-flow"
            / "ac_split_skill_references"
        )
        assert_natural_prompt(pb_scenario.prompt_path.read_text())

        self.assertIn(
            "ac_v1_user_files_commands_antigravity",
            eval_assisted_configure_live.LIVE_SCENARIOS,
        )
        ac_scenario = load_scenario(
            REPO_ROOT
            / "tests"
            / "evals"
            / "scenarios"
            / "assisted-configure"
            / "ac_v1_user_files_commands_antigravity"
        )
        assert_natural_prompt(ac_scenario.prompt_path.read_text())


class VaultMcpLiveHelperTests(unittest.TestCase):
    def test_create_scoped_vault_and_sync_mcp_config(self):
        import json
        import os
        from unittest import mock

        from tests.evals.lib.vault_mcp_live import (
            cleanup_vault,
            create_scoped_vault,
            sync_vault_mcp,
        )

        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name) / "proj"
        root.mkdir()
        fake_home = Path(tmp.name) / "home"
        fake_home.mkdir()
        vault = create_scoped_vault()
        self.addCleanup(cleanup_vault, vault)
        self.assertTrue((vault["scoped"] / "MARKER.md").is_file())
        self.assertIn("VAULT_LIVE_", vault["token"])
        self.assertNotEqual(vault["token"], vault["sibling"])

        version = recipe_version(REPO_ROOT / "catalog", "vault-canonical-store")
        materialize_project(root, "vault-canonical-store", version)
        with (
            mock.patch.dict(os.environ, {"HOME": str(fake_home)}),
            mock.patch("tests.evals.lib.vault_mcp_live.Path.home", return_value=fake_home),
        ):
            cfg = sync_vault_mcp(root, "claude")
        self.assertEqual(cfg, root / ".mcp.json")
        self.assertFalse(
            (fake_home / ".claude.json").exists(),
            "sync_vault_mcp must not mutate user's ~/.claude.json",
        )
        self.assertFalse(
            (
                root
                / "ai-specs"
                / "recipes"
                / "vault-canonical-store"
                / "bin"
                / "vault-fs-mcp.sh"
            ).exists()
        )
        data = json.loads(cfg.read_text())
        server = data["mcpServers"]["vault-canonical"]
        self.assertEqual(server["command"], "ai-specs")
        self.assertEqual(server["args"], ["mcp", "vault-fs"])
        self.assertIn("CANONICAL_VAULT_PATH", server.get("env", {}))


class HarnessPathTests(unittest.TestCase):
    def test_runtime_binary_optional(self):
        if not detect_runtime():
            self.skipTest("no supported runtime CLI installed")
        self.assertTrue(runtime_available())

    def test_claude_binary_optional(self):
        if not shutil.which("claude"):
            self.skipTest("claude CLI not installed")
        self.assertTrue(claude_available())



if __name__ == "__main__":
    unittest.main()
