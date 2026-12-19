"""Live jinna-mcp-recipe evals. Requires EVALS_LIVE=1."""

from __future__ import annotations

import sys
import unittest
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO_ROOT))

from tests.evals.lib.harness import live_enabled  # noqa: E402
from tests.evals.lib.recipe_runner import (  # noqa: E402
    run_named_scenario,
    selected_runtimes,
    selected_scenarios,
)

RECIPE_ID = "jinna-mcp-recipe"
LIVE_SCENARIOS: tuple[str, ...] = ("ac_http_oauth_env_refs_no_replay",)


def _selected_runtimes() -> list[str]:
    return selected_runtimes()


def _selected_scenarios() -> list[str]:
    return selected_scenarios(RECIPE_ID, LIVE_SCENARIOS)


@unittest.skipUnless(
    live_enabled() and bool(_selected_runtimes()),
    "set EVALS_LIVE=1 and ensure a supported runtime is on PATH",
)
class JinnaMcpRecipeLiveEvals(unittest.TestCase):
    def test_jinna_mcp_recipe_scenarios(self):
        selected = _selected_scenarios()
        self.assertTrue(selected, f"no {RECIPE_ID} scenarios selected")
        for scenario_id in selected:
            with self.subTest(scenario=f"{RECIPE_ID}/{scenario_id}"):
                run_named_scenario(self, recipe_id=RECIPE_ID, scenario_id=scenario_id)


if __name__ == "__main__":
    unittest.main()
