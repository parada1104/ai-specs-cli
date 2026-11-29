"""Phase 3 materialization tests for worktree-flow gate distribution.

`gate_impl` config validation and stamping (`auto | go` only), sentinel-upgrade
of pre-Go materialized gates, and invalid-value rejection. `gate_impl=bash` is
retired: sync must fail closed naming bash as removed.

Every materialize assertion goes through the native `ai-specs sync` verb (the
only producer of a synced project's gate wiring); the retired `python3
lib/_internal/recipe-materialize.py` transport is gone. The digest-recheck half
of this suite moved to `internal/gatebinary` with the port.
"""
from __future__ import annotations

import os
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from _blackbox import invoke, isolated_home  # noqa: E402

from tests.evals.lib.project_fixture import recipe_version  # noqa: E402

ROOT = Path(__file__).resolve().parents[1]


class WorktreeGatePhase3MaterializeTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base = Path(self.tmp.name)
        # A real VERSION file: the test pins stamped_gate_version to it.
        self.home = isolated_home(self.base)
        (self.home / "VERSION").unlink()
        (self.home / "VERSION").write_text("0.21.0\n")

    def _project(self, config_block: str = "") -> Path:
        proj = self.base / "proj"
        (proj / "ai-specs").mkdir(parents=True)
        (proj / "ai-specs" / "skills").mkdir()
        (proj / "ai-specs" / "commands").mkdir()
        ver = recipe_version(ROOT / "catalog", "worktree-flow")
        text = (
            "[project]\nname = 'fixture'\n\n"
            "[agents]\nenabled = ['claude']\n\n"
            f"[recipes.worktree-flow]\nenabled = true\nversion = \"{ver}\"\n"
        )
        if config_block:
            text = text.rstrip() + "\n" + config_block + "\n"
        (proj / "ai-specs" / "ai-specs.toml").write_text(text)
        return proj

    def _sync(self, proj: Path, *args: str):
        result = invoke(proj, "sync", *args, cli_home=self.home)
        return result

    def _hook(self, proj: Path) -> Path:
        return proj / "ai-specs" / "recipes" / "worktree-flow" / "hooks" / "worktree-gate.sh"

    def _legacy_hook(self, proj: Path) -> Path:
        return proj / "ai-specs" / "recipes" / "worktree-flow" / "hooks" / "worktree-gate-legacy.sh"

    def test_gate_impl_defaults_to_auto(self):
        """gate_impl=auto uses the installed CLI's worktree-gate route: no
        launcher is materialized and no separate gate binary is acquired."""
        proj = self._project()
        result = self._sync(proj)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertFalse(self._hook(proj).exists(),
                         "the gate launcher is CLI-served, never materialized")
        self.assertFalse((self.home / "cache" / "bin" / "worktree-gate").exists(),
                         "no separate gate binary may be acquired")

    def test_gate_impl_bash_rejected_at_sync(self):
        """gate_impl=bash is removed; sync must fail closed with auto | go."""
        proj = self._project(
            '[recipes.worktree-flow.config]\ngate_impl = "bash"'
        )
        result = self._sync(proj)
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        combined = result.stderr + result.stdout
        self.assertIn("bash", combined)
        self.assertIn("removed", combined)
        self.assertIn("auto | go", combined)
        self.assertFalse(
            self._legacy_hook(proj).exists(),
            "rejected bash must not materialize a legacy gate",
        )

    def test_gate_impl_go_is_accepted(self):
        """gate_impl=go is a valid pin; it also routes through the installed
        CLI, so neither the launcher nor a separate gate binary appears."""
        proj = self._project(
            '[recipes.worktree-flow.config]\ngate_impl = "go"'
        )
        result = self._sync(proj)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertFalse(self._hook(proj).exists(),
                         "the gate launcher is CLI-served, never materialized")
        self.assertFalse(
            self._legacy_hook(proj).exists(),
            "ordinary sync must not write LEGACY_HOOK_REL",
        )

    def test_ordinary_sync_never_creates_legacy_hook(self):
        proj = self._project()
        result = self._sync(proj)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertFalse(self._hook(proj).exists(), "the gate is CLI-served")
        cleanup = (
            proj / "ai-specs" / "recipes" / "worktree-flow"
            / "overrides" / "bin" / "worktree-cleanup.sh"
        )
        self.assertFalse(cleanup.exists(),
                         "cleanup is served by `ai-specs worktree-cleanup`")
        self.assertFalse(self._legacy_hook(proj).exists())

    def test_leftover_legacy_hook_is_not_rewritten(self):
        proj = self._project()
        leftover = self._legacy_hook(proj)
        leftover.parent.mkdir(parents=True, exist_ok=True)
        marker = b"LEFTOVER-INERT-BYTES-MUST-STAY\n"
        leftover.write_bytes(marker)
        leftover.chmod(0o644)
        result = self._sync(proj)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(leftover.read_bytes(), marker)
        self.assertFalse(os.access(leftover, os.X_OK),
                         "leftover must not be classified/refreshed to executable catalog bytes")

    def test_invalid_gate_impl_rejected_at_sync_with_enum(self):
        proj = self._project(
            '[recipes.worktree-flow.config]\ngate_impl = "rust"'
        )
        result = self._sync(proj)
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        combined = result.stderr + result.stdout
        self.assertIn("rust", combined)
        self.assertIn("auto | go", combined)
        self.assertNotIn(" | bash", combined)

    def test_pre_go_gate_is_untouched_by_sync_and_refresh(self):
        # A pre-Go materialized gate is no longer a sync target at all: the
        # launcher is CLI-served, so the stale file carries no record and no
        # renderer owns it. Sync (and --refresh-gates) leave those bytes alone;
        # doctor reports the stale launcher and names the fix (`rm` + sync).
        proj = self._project()
        hook = self._hook(proj)
        hook.parent.mkdir(parents=True, exist_ok=True)
        pre_go = (
            '#!/usr/bin/env bash\n'
            'stamped_gate_mode="always"\n'
            'stamped_gate_scope="auto"\n'
            'stamped_repo_topology="auto"\n'
            'exit 0\n'
        )
        hook.write_text(pre_go)

        result = self._sync(proj)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(hook.read_text(), pre_go,
                         "an unowned stale launcher must keep its bytes")

        result = self._sync(proj, "--refresh-gates")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(hook.read_text(), pre_go,
                         "the retired launcher is not a refresh target either")


if __name__ == "__main__":
    unittest.main()
