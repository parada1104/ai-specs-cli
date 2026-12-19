"""Deterministic contract checks for the assisted-configure live client."""
from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from tests.evals.eval_assisted_configure_live import (
    _assert_helper_invocation,
    _assert_ledger_mode_changed,
    _assert_path_contract,
    _assert_structured_report,
)


class AssistedConfigureEvalContractTests(unittest.TestCase):
    def test_path_contract_checks_required_and_forbidden_globs(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "ai-specs").mkdir()
            (root / "ai-specs" / "ai-specs.toml").write_text("manifest")
            contract = {
                "required_path_globs": ["ai-specs/ai-specs.toml"],
                "forbidden_path_globs": [".worktrees/**"],
            }
            _assert_path_contract(self, root, ["ai-specs/ai-specs.toml"], contract, "apply")
            with self.assertRaises(AssertionError):
                _assert_path_contract(self, root, [".worktrees/topic/file"], contract, "apply")

    def test_ledger_mode_assertion_requires_expected_materialized_value(self):
        with tempfile.TemporaryDirectory() as tmp:
            manifest = Path(tmp) / "ai-specs" / "ai-specs.toml"
            manifest.parent.mkdir()
            manifest.write_text(
                '[recipes.tracker-flow.config]\n'
                'provider = "trello"\n'
                'board_id = "7WKHD7dO"\n'
                'ledger_mode = "warn"\n'
            )
            _assert_ledger_mode_changed(self, Path(tmp), "warn", "apply")
            with self.assertRaises(AssertionError):
                _assert_ledger_mode_changed(self, Path(tmp), "off", "apply")
    def test_apply_oracle_requires_noninteractive_helper_invocation(self):
        transcript = 'run: ai-specs recipe configure tracker-flow --set board_id=...'
        _assert_helper_invocation(self, transcript, "ai-specs recipe configure tracker-flow", "apply")
        with self.assertRaises(AssertionError):
            _assert_helper_invocation(self, "I applied the config directly", "ai-specs recipe configure tracker-flow", "apply")

    def test_apply_oracle_requires_structured_report_fields(self):
        report = '{"report_version": 1, "status": "ok", "applied": {}, "sync": {}, "verify": {}}'
        _assert_structured_report(self, report, ["status", "applied", "sync", "verify"], "apply")
        table_report = (
            "| field | value |\n"
            "|---|---|\n"
            "| **report_version** | 1 |\n"
            "| `status` | `ok` |\n"
            "| `applied.changed` | `ledger_mode`: `off` -> `warn` |\n"
            "| sync | ran: true |\n"
            "| verify | doctor_exit: 0 |\n"
        )
        _assert_structured_report(self, table_report, ["status", "applied", "sync", "verify"], "apply")
        with self.assertRaises(AssertionError):
            _assert_structured_report(self, '{"status": "ok", "sync": {}}', ["status", "applied", "sync", "verify"], "apply")
        with self.assertRaises(AssertionError):
            _assert_structured_report(
                self,
                "| report_version | 1 |\n| status | ok |\n| applied | |\n| sync | ok |\n| verify | ok |\n",
                ["status", "applied", "sync", "verify"],
                "apply",
            )
        with self.assertRaises(AssertionError):
            _assert_structured_report(
                self,
                "| report_version | --- |\n| status | ok |\n| applied | ok |\n| sync | ok |\n| verify | ok |\n",
                ["status", "applied", "sync", "verify"],
                "apply",
            )
        with self.assertRaises(AssertionError):
            _assert_structured_report(
                self,
                "| report_version | 1 |\n| status | - |\n| applied | ok |\n| sync | ok |\n| verify | ok |\n",
                ["status", "applied", "sync", "verify"],
                "apply",
            )



if __name__ == "__main__":
    unittest.main()
