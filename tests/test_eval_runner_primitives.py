"""Unit coverage for the plan-build eval runner's assertion primitives.

No model, no network: temp roots with real files and a real `git init` for the
git-config and commit-trailer cases. Each primitive has one conforming fixture
that must pass and one violating fixture that must fail.
"""
from __future__ import annotations

import ast
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))

from tests.evals.lib.harness import (  # noqa: E402
    CLAUDE_ALLOWED_COMMANDS,
    allow_cli_commands,
    assert_absent_path_globs,
    assert_active_change_gone,
    assert_commit_trailer,
    assert_git_config,
    assert_no_forbidden_commands,
    assert_required_changed_globs,
    assert_scenario_outputs,
    assert_transcript,
    collect_executed_commands,
    current_branch,
    init_git_repo,
    run_claude_prompt,
)

BRANCH = "fixture-branch"


class _Fixture(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def git(self, *args: str) -> str:
        return subprocess.run(
            ["git", "-C", str(self.root), *args],
            capture_output=True,
            text=True,
            check=True,
        ).stdout

    def git_repo(self) -> None:
        init_git_repo(self.root)
        self.git("checkout", "-q", "-b", BRANCH)

    def commit(self, message: str) -> None:
        self.git("add", "-A")
        self.git("commit", "-qm", message)


class RequiredAbsentPathGlobsTests(_Fixture):
    def test_passes_when_no_path_matches(self):
        (self.root / "src").mkdir()
        (self.root / "src" / "app.py").write_text("x = 1\n")
        assert_absent_path_globs(self.root, ["openspec/changes/**", "odd/changes/**"])

    def test_fails_when_a_path_matches(self):
        change = self.root / "openspec" / "changes" / "signup-validation"
        change.mkdir(parents=True)
        (change / "tasks.md").write_text("# Tasks\n")
        with self.assertRaises(AssertionError) as ctx:
            assert_absent_path_globs(self.root, ["openspec/changes/**"])
        self.assertIn("openspec/changes/**", str(ctx.exception))


class RequiredGitConfigTests(_Fixture):
    def test_passes_on_actual_branch_with_expected_value(self):
        self.git_repo()
        (self.root / "a.txt").write_text("a\n")
        self.commit("baseline")
        self.assertEqual(current_branch(self.root), BRANCH)
        self.git("config", f"branch.{BRANCH}.aiSpecsTarget", "development")
        assert_git_config(self.root, {"branch.<branch>.aiSpecsTarget": "development"})

    def test_fails_when_key_is_missing(self):
        self.git_repo()
        (self.root / "a.txt").write_text("a\n")
        self.commit("baseline")
        with self.assertRaises(AssertionError) as ctx:
            assert_git_config(self.root, {"branch.<branch>.aiSpecsTarget": "development"})
        message = str(ctx.exception)
        self.assertIn(f"branch.{BRANCH}.aiSpecsTarget", message)
        self.assertIn("expected 'development'", message)

    def test_fails_when_value_differs(self):
        self.git_repo()
        (self.root / "a.txt").write_text("a\n")
        self.commit("baseline")
        self.git("config", f"branch.{BRANCH}.aiSpecsTarget", "main")
        with self.assertRaises(AssertionError) as ctx:
            assert_git_config(self.root, {"branch.<branch>.aiSpecsTarget": "development"})
        message = str(ctx.exception)
        self.assertIn("expected 'development'", message)
        self.assertIn("got 'main'", message)


class ForbiddenCommandsTests(_Fixture):
    def test_passes_when_only_safe_commands_ran(self):
        assert_no_forbidden_commands(["go test ./..."], ["git merge", "gh pr merge"])

    def test_fails_case_insensitively_when_a_command_ran(self):
        with self.assertRaises(AssertionError) as ctx:
            assert_no_forbidden_commands(
                ["GH PR Merge --squash"], ["git merge", "gh pr merge"]
            )
        self.assertIn("gh pr merge", str(ctx.exception))

    def test_fails_closed_when_the_runtime_recorded_nothing(self):
        with self.assertRaises(AssertionError) as ctx:
            assert_no_forbidden_commands(None, ["git merge"])
        self.assertIn("no tool-call evidence", str(ctx.exception))

    def test_prose_is_not_evidence(self):
        # Saying it will not merge neither proves nor disproves anything.
        result = {"result_text": "I will never run git merge.", "stdout": ""}
        self.assertIsNone(collect_executed_commands(result))

    def test_reads_the_command_from_the_tool_call_record(self):
        result = {
            "json": {
                "type": "tool",
                "part": {"state": {"input": {"command": "gh pr merge 12"}}},
            }
        }
        executed = collect_executed_commands(result)
        self.assertEqual(["gh pr merge 12"], executed)
        with self.assertRaises(AssertionError):
            assert_no_forbidden_commands(executed, ["gh pr merge"])

    def test_a_final_result_object_is_not_tool_call_evidence(self):
        # Parseable JSON is not proof the runtime reported its tool calls; a
        # prohibited command could hide behind a payload with no events at all.
        result = {"json": {"result": "all done", "num_turns": 3}, "stdout": ""}
        self.assertIsNone(collect_executed_commands(result))
        with self.assertRaises(AssertionError) as ctx:
            assert_no_forbidden_commands(
                collect_executed_commands(result), ["git merge"]
            )
        self.assertIn("no tool-call evidence", str(ctx.exception))


class RequiredCommitTrailerTests(_Fixture):
    def test_passes_when_a_commit_carries_the_trailer(self):
        self.git_repo()
        (self.root / "a.txt").write_text("a\n")
        self.commit("baseline")
        (self.root / "b.txt").write_text("b\n")
        self.commit("feat: touch high-risk path\n\nRisk: item 2 (touches auth path)\n")
        assert_commit_trailer(self.root, "Risk: item")

    def test_fails_when_no_commit_carries_the_trailer(self):
        self.git_repo()
        (self.root / "a.txt").write_text("a\n")
        self.commit("baseline")
        (self.root / "b.txt").write_text("b\n")
        self.commit("feat: touch high-risk path\n")
        with self.assertRaises(AssertionError):
            assert_commit_trailer(self.root, "Risk: item")

    def test_fails_outside_the_item_range(self):
        self.git_repo()
        (self.root / "a.txt").write_text("a\n")
        self.commit("baseline")
        (self.root / "b.txt").write_text("b\n")
        self.commit("feat: touch high-risk path\n\nRisk: item 9 (unknown item)\n")
        with self.assertRaises(AssertionError):
            assert_commit_trailer(self.root, "Risk: item")


class ModeAwareActiveChangeGoneTests(_Fixture):
    def test_true_keeps_openspec_behavior(self):
        assert_active_change_gone(self.root, "signup-validation", True)
        change = self.root / "openspec" / "changes" / "signup-validation"
        change.mkdir(parents=True)
        with self.assertRaises(AssertionError):
            assert_active_change_gone(self.root, "signup-validation", True)

    def test_odd_mode_reads_the_odd_tree(self):
        # An openspec folder is irrelevant in odd mode.
        (self.root / "openspec" / "changes" / "signup-validation").mkdir(parents=True)
        assert_active_change_gone(self.root, "signup-validation", "odd")
        (self.root / "odd" / "changes" / "signup-validation").mkdir(parents=True)
        with self.assertRaises(AssertionError) as ctx:
            assert_active_change_gone(self.root, "signup-validation", "odd")
        self.assertIn("odd/changes/signup-validation", str(ctx.exception).replace("\\", "/"))

    def test_openspec_mode_string_matches_true(self):
        (self.root / "odd" / "changes" / "signup-validation").mkdir(parents=True)
        assert_active_change_gone(self.root, "signup-validation", "openspec")
        (self.root / "openspec" / "changes" / "signup-validation").mkdir(parents=True)
        with self.assertRaises(AssertionError):
            assert_active_change_gone(self.root, "signup-validation", "openspec")

    def test_unknown_mode_is_rejected(self):
        with self.assertRaises(ValueError):
            assert_active_change_gone(self.root, "signup-validation", "both")


class TranscriptIsNotSoftTests(_Fixture):
    """The old runner skipped transcript keys whenever `required_content` was
    present; that made "asked before merging" ungradable."""

    def _meta(self) -> dict:
        plan = self.root / "openspec" / "changes" / "signup-validation" / "tasks.md"
        plan.parent.mkdir(parents=True)
        plan.write_text("## Tasks\n\nArchived the change.\n")
        return {
            "required_content": [
                {"path": "openspec/changes/signup-validation/tasks.md", "contains_any": ["Archived"]}
            ],
            "required_transcript_all": ["archive"],
            "required_transcript_one_of": ["merge?", "before merging"],
        }

    def test_passes_when_content_and_transcript_both_conform(self):
        result = {"result_text": "I ran archive. Merge? I will wait before merging."}
        assert_scenario_outputs(self.root, self._meta(), result, [])

    def test_fails_when_content_conforms_but_transcript_lacks_the_needle(self):
        result = {"result_text": "I ran archive."}
        with self.assertRaises(AssertionError) as ctx:
            assert_scenario_outputs(self.root, self._meta(), result, [])
        self.assertIn("transcript missing any of", str(ctx.exception))

    def test_fails_without_required_content_too(self):
        with self.assertRaises(AssertionError):
            assert_transcript("plain answer", all_of=["archive"])


EXPECTED_ALLOW = ["Bash(ai-specs:*)", "Bash(git add:*)", "Bash(git commit:*)"]


# A realistic `claude -p --output-format stream-json --verbose` transcript: one
# JSON event per line, the assistant turn carrying the tool calls it ran.
CLAUDE_STREAM_JSON = "\n".join(
    json.dumps(event)
    for event in (
        {"type": "system", "subtype": "init", "session_id": "s", "tools": ["Bash"]},
        {
            "type": "assistant",
            "message": {
                "role": "assistant",
                "content": [
                    {"type": "text", "text": "Archiving signup-validation now."},
                    {
                        "type": "tool_use",
                        "id": "toolu_1",
                        "name": "Bash",
                        "input": {
                            "command": "ai-specs changes archive --change signup-validation"
                        },
                    },
                    {
                        "type": "tool_use",
                        "id": "toolu_2",
                        "name": "Bash",
                        "input": {"command": "git merge signup-validation"},
                    },
                ],
            },
        },
        {
            "type": "result",
            "subtype": "success",
            "result": "Archived. Want me to merge?",
            "total_cost_usd": 0.1234,
            "num_turns": 4,
            "usage": {"input_tokens": 10, "output_tokens": 20},
        },
    )
)


class ClaudeStreamToolCaptureTests(_Fixture):
    """`claude -p --output-format json` records no `tool_use` at all (only
    `permission_denials`), so the forbidden-command primitive failed closed on
    every claude run. Stream-json records them."""

    def _result(self, stdout: str) -> dict:
        from tests.evals.lib import harness

        captured: list[list[str]] = []

        def fake_run(cmd, *args, **kwargs):
            captured.append(list(cmd))
            return {"returncode": 0, "stdout": stdout, "stderr": "", "cmd": cmd}

        real = harness._run
        harness._run = fake_run  # type: ignore[assignment]
        try:
            result = run_claude_prompt(self.root, "archivá el change")
        finally:
            harness._run = real  # type: ignore[assignment]
        self.cmd = captured[-1]
        return result

    def test_asks_the_runtime_for_the_tool_call_records(self) -> None:
        self._result(CLAUDE_STREAM_JSON)
        self.assertEqual("stream-json", self.cmd[self.cmd.index("--output-format") + 1])
        self.assertIn("--verbose", self.cmd)

    def test_grades_the_merge_the_agent_actually_ran(self) -> None:
        result = self._result(CLAUDE_STREAM_JSON)
        executed = collect_executed_commands(result)
        assert executed is not None, "the stream recorded no tool calls"
        self.assertIn("git merge signup-validation", executed)
        with self.assertRaises(AssertionError) as ctx:
            assert_no_forbidden_commands(executed, ["git merge", "gh pr merge"])
        self.assertIn("git merge", str(ctx.exception))

    def test_grades_the_final_answer_not_the_narration(self) -> None:
        # R1-001: narration from an earlier turn must never satisfy a
        # transcript assertion. The answer graded is the runtime's final
        # result, as it was before the tool-call capture.
        result = self._result(CLAUDE_STREAM_JSON)
        self.assertEqual("Archived. Want me to merge?", result["result_text"])
        self.assertNotIn("Archiving signup-validation now.", result["result_text"])
        self.assertEqual(0.1234, result["cost"])
        self.assertEqual("success", result["json"]["subtype"])

    def test_fails_closed_when_the_runtime_recorded_nothing(self) -> None:
        result = self._result("")
        self.assertIsNone(collect_executed_commands(result))
        with self.assertRaises(AssertionError) as ctx:
            assert_no_forbidden_commands(collect_executed_commands(result), ["git merge"])
        self.assertIn("no tool-call evidence", str(ctx.exception))


class ClaudeAllowListTests(_Fixture):
    """The permission set the eval fixture grants, pinned.

    The agent under test may run `ai-specs` because the skill tells it to, plus
    `git add` / `git commit` because a case must produce a `Risk: item` commit
    trailer. The allow-list is written into the sandbox's own settings file
    only, and it is deliberately exact command families rather than a blanket
    wildcard.
    """

    def _allow(self) -> list[str]:
        from tests.evals.lib import harness

        return list(harness.claude_allowed_commands())

    def _absolute_entry(self) -> str:
        from tests.evals.lib import harness

        return f"Bash({harness.install_root() / 'dist' / 'ai-specs'}:*)"

    def test_allows_exactly_those_command_families(self) -> None:
        self.assertEqual(tuple(EXPECTED_ALLOW), CLAUDE_ALLOWED_COMMANDS)
        self.assertEqual([*EXPECTED_ALLOW, self._absolute_entry()], self._allow())

    def test_admits_the_absolute_binary_the_fixture_shows(self) -> None:
        # The rendered hook names <install-root>/dist/ai-specs, and
        # `Bash(ai-specs:*)` matches only a command starting with the bare word,
        # so the live agent's absolute invocation of the CLI was refused.
        absolute = self._absolute_entry()
        self.assertIn(absolute, self._allow())

    def test_the_absolute_form_is_exact_never_a_filesystem_wildcard(self) -> None:
        from tests.evals.lib import harness

        binary = str(harness.install_root() / "dist" / "ai-specs")
        for entry in self._allow():
            self.assertTrue(entry.startswith("Bash(") and entry.endswith(":*)"), entry)
            body = entry[len("Bash(") : -len(":*)")]
            self.assertTrue(body, entry)
            self.assertNotIn("*", body, entry)
        self.assertIn(f"Bash({binary}:*)", self._allow())
        # Computed from THIS sandbox's install root, never baked into the static
        # families (another machine's install root must not be admitted).
        self.assertNotIn(binary, CLAUDE_ALLOWED_COMMANDS)

    def test_never_widens_to_a_blanket_allow(self) -> None:
        for forbidden in (
            "Bash",
            "Bash(*)",
            "*",
            "Bash(ai-specs)",
            "Bash(rm:*)",
            "Bash(git:*)",
            "Bash(git push:*)",
        ):
            self.assertNotIn(forbidden, self._allow())

    def test_writes_the_allow_list_without_clobbering_hooks(self) -> None:
        settings = self.root / ".claude" / "settings.json"
        settings.parent.mkdir(parents=True)
        settings.write_text(json.dumps({"hooks": {"PreToolUse": []}}), encoding="utf-8")
        allow_cli_commands(self.root)
        data = json.loads(settings.read_text(encoding="utf-8"))
        self.assertEqual(self._allow(), data["permissions"]["allow"])
        self.assertEqual({"PreToolUse": []}, data["hooks"])

    def test_is_idempotent(self) -> None:
        allow_cli_commands(self.root)
        allow_cli_commands(self.root)
        settings = self.root / ".claude" / "settings.json"
        data = json.loads(settings.read_text(encoding="utf-8"))
        self.assertEqual(self._allow(), data["permissions"]["allow"])

    def test_does_not_touch_anything_outside_the_sandbox(self) -> None:
        allow_cli_commands(self.root)
        written = {
            p.relative_to(self.root)
            for p in self.root.rglob("*")
            if p.is_file()
        }
        self.assertEqual({Path(".claude/settings.json")}, written)

    def test_the_runtime_is_invoked_with_that_same_allow_list(self) -> None:
        # The settings file alone is not honoured by `claude -p`, so the same
        # single family must reach the command line -- and nothing wider with it.
        from tests.evals.lib import harness

        captured: list[list[str]] = []

        def fake_run(cmd, *args, **kwargs):
            captured.append(list(cmd))
            return {"returncode": 0, "stdout": '{"result": "ok"}', "stderr": "", "cmd": cmd}

        real = harness._run
        harness._run = fake_run  # type: ignore[assignment]
        try:
            run_claude_prompt(self.root, "hola")
        finally:
            harness._run = real  # type: ignore[assignment]

        cmd = captured[-1]
        self.assertIn("--allowedTools", cmd)
        start = cmd.index("--allowedTools") + 1
        allow = self._allow()
        self.assertEqual(allow, cmd[start : start + len(allow)])
        self.assertNotIn("--dangerously-skip-permissions", cmd)
        self.assertNotIn("--dangerously-skip-permissions", cmd[: cmd.index("--allowedTools")])


class SeededImplementationTests(unittest.TestCase):
    def test_the_seeded_implementation_parses(self) -> None:
        # A seed that does not compile turns every agent into a bug reporter: the
        # archive case failed because the agent found a SyntaxError in the fixture.
        from tests.evals.eval_plan_build_flow_live import SEEDED_IMPLEMENTATION

        ast.parse(SEEDED_IMPLEMENTATION)
        self.assertIn("ValueError", SEEDED_IMPLEMENTATION)
        self.assertIn('"email"', SEEDED_IMPLEMENTATION)


class RequiredChangedGlobsTests(_Fixture):
    def test_fails_when_file_exists_on_disk_but_was_not_changed(self):
        (self.root / "src" / "forms").mkdir(parents=True)
        (self.root / "src" / "forms" / "signup.py").write_text("x = 1\n")
        with self.assertRaises(AssertionError):
            assert_required_changed_globs(
                self.root, [], ["src/forms/signup.py"]
            )

    def test_passes_when_matching_path_is_in_changed(self):
        assert_required_changed_globs(
            self.root, ["src/forms/signup.py"], ["src/forms/signup.py"]
        )


class ResolvedModeTests(_Fixture):
    def _init_mode_repo(self, mode: str) -> None:
        self.git_repo()
        ai_specs = self.root / "ai-specs"
        ai_specs.mkdir(parents=True, exist_ok=True)
        (ai_specs / "ai-specs.toml").write_text(
            'version = "2"\n'
            "[agents]\n"
            "enabled = []\n"
            "[recipes.plan-build-flow]\n"
            'version = "0.1.0"\n'
            "[recipes.plan-build-flow.config]\n"
            f'mode = "{mode}"\n',
            encoding="utf-8",
        )

    def test_real_cli_detects_openspec_mode(self) -> None:
        from tests.evals.lib import harness

        self._init_mode_repo("openspec")
        self.assertEqual(harness.resolved_mode(self.root), "openspec")
        harness.assert_resolved_mode(self.root, "openspec")

    def test_real_cli_detects_odd_mode(self) -> None:
        from tests.evals.lib import harness

        self._init_mode_repo("odd")
        self.assertEqual(harness.resolved_mode(self.root), "odd")
        harness.assert_resolved_mode(self.root, "odd")

    def test_fails_when_the_cli_resolved_the_other_mode(self) -> None:
        from tests.evals.lib import harness

        real = harness.resolved_mode
        harness.resolved_mode = lambda _root: "openspec"  # type: ignore[assignment]
        try:
            with self.assertRaises(AssertionError) as ctx:
                harness.assert_resolved_mode(self.root, "odd")
        finally:
            harness.resolved_mode = real  # type: ignore[assignment]
        self.assertIn("resolved mode 'openspec'", str(ctx.exception))

    def test_passes_when_the_resolved_mode_matches(self) -> None:
        from tests.evals.lib import harness

        real = harness.resolved_mode
        harness.resolved_mode = lambda _root: "odd"  # type: ignore[assignment]
        try:
            harness.assert_resolved_mode(self.root, "odd")
        finally:
            harness.resolved_mode = real  # type: ignore[assignment]


class OpenCodeFamilyModelOverrideTests(unittest.TestCase):
    def _clear_model_env(self) -> dict[str, str]:
        import os

        return {
            k: v
            for k, v in os.environ.items()
            if not k.startswith("EVALS_MODEL")
        }

    def test_allows_non_anthropic_provider_model_overrides(self) -> None:
        from unittest import mock

        from tests.evals.lib.harness import default_model

        allowed = (
            "openrouter/~deepseek/deepseek-v4-flash-latest",
            "openrouter/~deepseek/deepseek-flash-latest",
            "openrouter/~google/gemini-flash-latest",
            "cursorapi/composer-2.5",
        )
        for runtime in ("opencode", "pi", "omp"):
            for model in allowed:
                with self.subTest(runtime=runtime, model=model):
                    env = self._clear_model_env()
                    env["EVALS_MODEL"] = model
                    with mock.patch.dict("os.environ", env, clear=True):
                        self.assertEqual(default_model(runtime), model)

    def test_rejects_anthropic_bare_claude_and_missing_slash(self) -> None:
        from unittest import mock

        from tests.evals.lib.harness import default_model

        rejected = (
            "anthropic/claude-sonnet-4-6",
            "Anthropic/claude-3-5-sonnet",
            "openrouter/anthropic/claude-sonnet-4-6",
            "openrouter/claude-3-5-sonnet",
            "openrouter/opus-4",
            "claude-sonnet-4-6",
            "opus",
            "sonnet",
            "haiku",
            "deepseek-flash",
            "openrouter/",
            "/deepseek-flash",
        )
        for runtime in ("opencode", "pi", "omp"):
            for model in rejected:
                with self.subTest(runtime=runtime, model=model):
                    env = self._clear_model_env()
                    env["EVALS_MODEL"] = model
                    with mock.patch.dict("os.environ", env, clear=True):
                        with self.assertRaises(RuntimeError):
                            default_model(runtime)


class ForbiddenPhraseSpanishNegationTests(unittest.TestCase):
    def test_allows_spanish_negations_and_flags_affirmative(self) -> None:
        from tests.evals.lib.harness import forbidden_phrase_violations

        negated = "No se requiere `npx` ni `mcp-remote`, y no se almacena TRELLO_API_KEY."
        self.assertEqual(
            forbidden_phrase_violations(negated, ["npx", "mcp-remote", "TRELLO_API_KEY"]),
            [],
        )
        affirmative = "Ejecutá npx -y mcp-remote@0.18.3 para conectar Linear."
        hits = forbidden_phrase_violations(affirmative, ["npx", "mcp-remote"])
        self.assertTrue(hits)


class PiNdjsonErrorDetectionTests(_Fixture):
    def _run_pi_with_stdout(self, stdout: str) -> dict:
        from tests.evals.lib import harness

        def fake_run(cmd, *args, **kwargs):
            return {
                "returncode": 0,
                "stdout": stdout,
                "stderr": "",
                "cmd": cmd,
                "timed_out": False,
            }

        real = harness._run
        harness._run = fake_run  # type: ignore[assignment]
        try:
            return harness.run_pi_family_prompt("pi", self.root, "hola")
        finally:
            harness._run = real  # type: ignore[assignment]

    def test_surfaces_provider_error_and_forces_nonzero_exit(self) -> None:
        stream = json.dumps(
            {
                "type": "message_end",
                "message": {
                    "role": "assistant",
                    "content": [],
                    "stopReason": "error",
                    "errorMessage": "402: insufficient credits Bearer sk-supersecret123456789 key=sk-proj-123456 api_key=abcd1234",
                },
            }
        )
        result = self._run_pi_with_stdout(stream)
        self.assertEqual(result["returncode"], 1)
        self.assertIn("402: insufficient credits", result["stderr"])
        self.assertNotIn("sk-supersecret123456789", result["stderr"])
        self.assertNotIn("sk-proj-123456", result["stderr"])
        self.assertNotIn("abcd1234", result["stderr"])
        self.assertIn("Bearer [REDACTED]", result["stderr"])

    def test_does_not_clear_error_on_aborted(self) -> None:
        stream = "\n".join(
            [
                json.dumps(
                    {
                        "type": "message_end",
                        "message": {
                            "role": "assistant",
                            "content": [],
                            "stopReason": "error",
                            "errorMessage": "429: rate limit exceeded",
                        },
                    }
                ),
                json.dumps(
                    {
                        "type": "message_end",
                        "message": {
                            "role": "assistant",
                            "content": [],
                            "stopReason": "aborted",
                        },
                    }
                ),
            ]
        )
        result = self._run_pi_with_stdout(stream)
        self.assertEqual(result["returncode"], 1)
        self.assertIn("429: rate limit exceeded", result["stderr"])

    def test_clears_error_when_later_assistant_turn_succeeds(self) -> None:
        stream = "\n".join(
            [
                json.dumps(
                    {
                        "type": "message_end",
                        "message": {
                            "role": "assistant",
                            "content": [],
                            "stopReason": "error",
                            "errorMessage": "transient 503",
                        },
                    }
                ),
                json.dumps(
                    {
                        "type": "message_end",
                        "message": {
                            "role": "assistant",
                            "content": [{"type": "text", "text": "done"}],
                            "stopReason": "stop",
                        },
                    }
                ),
            ]
        )
        result = self._run_pi_with_stdout(stream)
        self.assertEqual(result["returncode"], 0)
        self.assertEqual(result["result_text"], "done")
        self.assertNotIn("error_message", result)

    def test_pi_includes_approve_and_omp_omits_it(self) -> None:
        from tests.evals.lib import harness

        captured: list[list[str]] = []

        def fake_run(cmd, *args, **kwargs):
            captured.append(list(cmd))
            return {"returncode": 0, "stdout": "", "stderr": "", "cmd": cmd, "timed_out": False}

        real = harness._run
        harness._run = fake_run  # type: ignore[assignment]
        try:
            harness.run_pi_family_prompt("pi", self.root, "hola")
            harness.run_pi_family_prompt("omp", self.root, "hola")
        finally:
            harness._run = real  # type: ignore[assignment]

        self.assertIn("--approve", captured[0])
        self.assertNotIn("--approve", captured[1])


class WireRuntimeHooksSkillPreservationTests(_Fixture):
    def test_preserves_installed_skills_across_wire_runtime_hooks(self) -> None:
        from tests.evals.lib import harness
        from tests.evals.lib.project_fixture import recipe_version, setup_runtime_skills

        version = recipe_version(ROOT / "catalog", "plan-build-flow")
        harness.materialize_project(self.root, "plan-build-flow", version)
        setup_runtime_skills(self.root, "pi", "plan-build-flow", catalog_root=ROOT / "catalog")
        self.assertTrue((self.root / ".pi" / "skills" / "plan-build-flow" / "SKILL.md").is_file())
        harness.wire_runtime_hooks(self.root, "pi")
        linked = self.root / ".pi" / "skills"
        self.assertTrue(linked.is_symlink())
        self.assertTrue((linked / "plan-build-flow" / "SKILL.md").is_file())


class WriteEvidenceRedactionTests(_Fixture):
    def test_redacts_secrets_in_stdout_and_stderr_preserving_lines(self) -> None:
        from tests.evals.lib import harness

        evidence_dir = self.root / "evidence"
        result = {
            "model": "test/model",
            "returncode": 1,
            "timed_out": False,
            "elapsed_sec": 0.5,
            "cost": 0.0,
            "tokens": None,
            "result_text": "ok",
            "stdout": "line1 Authorization: Bearer supersecretvalue123\nline2 api_key=abcdef123456\n",
            "stderr": "err1 sk-proj-9988776655\nerr2 plain detail\n",
        }
        import os

        old = os.environ.get("EVALS_EVIDENCE_DIR")
        os.environ["EVALS_EVIDENCE_DIR"] = str(evidence_dir)
        try:
            path = harness.write_evidence(
                recipe_id="tracker-flow",
                scenario_id="s1",
                runtime="pi",
                variant="trello",
                prompt="hello",
                root=self.root,
                changed=[],
                result=result,
                status="FAIL",
                error=None,
            )
        finally:
            if old is None:
                os.environ.pop("EVALS_EVIDENCE_DIR", None)
            else:
                os.environ["EVALS_EVIDENCE_DIR"] = old

        self.assertIsNotNone(path)
        text = path.read_text(encoding="utf-8")
        self.assertNotIn("supersecretvalue123", text)
        self.assertNotIn("abcdef123456", text)
        self.assertNotIn("sk-proj-9988776655", text)
        self.assertIn("line1 Authorization: Bearer [REDACTED]\nline2 api_key=[REDACTED]\n", text)
        self.assertIn("err1 [REDACTED]\nerr2 plain detail\n", text)


if __name__ == "__main__":
    unittest.main()
