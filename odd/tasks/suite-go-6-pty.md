# Encargo 12 batch 6 — Go PTY harness and the `recipe add` interactive paths

Sixth batch, and the first of the interactive layer Robert made mandatory (S13). It lands the Go
pseudo-terminal harness and uses it to close the gap this program reported in batch 4: six
`recipe_add` tests named `tty_*` that had never driven an interactive path.

## Specs

- S1. The PTY harness SHALL be a real pseudo-terminal: the child gets it as its controlling tty.
- S2. Staging SHALL answer prompts in order by waiting for markers, and SHALL resume the marker
  search after the consumed marker, so a marker delivered in the same chunk as the previous one is
  still answered rather than lost.
- S3. Every run SHALL be bounded by a timeout that fails the test with the captured output instead
  of hanging the suite.
- S4. The harness SHALL add no dependency: `syscall` and platform ioctls on darwin and linux, and
  an explicit `t.Skip` anywhere else.
- S5. The six `recipe_add` `tty_*` paths SHALL gain real PTY coverage for the prompts they are
  named after, with the observable consequence asserted (manifest text, env file, absence).
- S6. The harness SHALL NOT be a pipe in disguise: a test SHALL prove the child sees a terminal.
- S7. Interactive assertions SHALL pin substrings plus the exact resulting manifest rather than a
  full ANSI transcript, and SHALL say why.

## Census of this batch

| Item | Tests |
|---|---|
| `test_pty_harness.py` (coalesced-chunk regression) | 1 |
| Harness self-proof (controlling terminal) | 1 |
| `recipe_add` interactive paths (new coverage, S5) | 9 PTY + 1 piped counterpart |
| **Total** | **12 new, package at 258** |

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1-S4, S6 | PTY harness: `RunPTY`, staged markers, resume-after-consumed-needle, timeouts, darwin/linux/skip | inline | one |
| T2 | S5, S7 | Real PTY coverage for the six `recipe_add` interactive paths | worker | one |
| T3 | S5, S11, S12 | Verify, grade locally, open the PR | inline | one |

## Verification

| Spec | Check |
|------|-------|
| S1 | `TestPTYChildGetsAControllingTerminal` runs `tty` in the child and gets a `/dev/` path |
| S2 | `TestPTYSecondMarkerInSameChunkStillFires` (the `test_pty_harness.py` case) |
| S3 | every `PTYSpec` sets a `Timeout`; an unmet marker fails with the output rather than hanging |
| S4 | `git diff --stat go.mod` is empty and `go.sum` does not exist |
| S5 | 9 PTY tests in `recipe_add_tty_test.go` |
| S6 | same check as S1 |
| S7 | file header comment in `recipe_add_tty_test.go` |

## Log

L1 (verbatim): «Requisito nuevo de Robert para el programa suite-go: la cobertura INTERACTIVA es obligatoria (hubs, wizards, TUI), porque probarlos a mano no es opción. Hoy la suite Python sí la tiene vía PTY: tests/test_init_tui.py (32) y tests/test_hub_tui.py (15) con _spawn_pty (y tests/test_pty_harness.py). Instrucciones: (1) esos ficheros NO se retiran ni se convierten a no-TTY: se portan con un harness PTY en Go dentro de internal/blackbox (pseudo-terminal real, envío de teclas por etapas con espera de marcadores, timeouts y la corrección de 'resume after consumed needle' que ya tenía el Python). Prefiere no añadir dependencias de terceros (posix_openpt/ioctl vía syscall en darwin/linux, con skip explícito en plataformas sin PTY); si de verdad hace falta una dependencia, detente y repórtamelo antes. (2) Cubre además el hueco que reportaste: los 6 tests 'TTY…' de recipe_add que nunca probaron la ruta interactiva → añade tests PTY reales para esos caminos. (3) Mete esto en el roadmap como lote(s) propio(s) y priorízalo justo después del lote 5. El criterio de merge vigente aplica igual.»

L2 (evidence): no dependency was added. `go.mod` still carries exactly one `require`, the
repository's own nested gate module pinned by `replace`, and there is no `go.sum`. The PTY is
opened with `syscall` only: darwin uses `/dev/ptmx` plus `TIOCPTYGRANT`/`TIOCPTYUNLK`/`TIOCPTYGNAME`
and `TIOCSWINSZ`; linux uses `/dev/ptmx` plus `TIOCSPTLCK`/`TIOCGPTN` and `TIOCSWINSZ`. A
`!darwin && !linux` file returns an error so `RunPTY` skips instead of failing.

L3 (evidence): the child really is on a terminal. `RunPTY` sets
`SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}` with the slave as stdin, and
`TestPTYChildGetsAControllingTerminal` runs `tty` in the child and reads a `/dev/` path back.

L4 (evidence): the resume-after-consumed-needle correction is proven by porting
`test_pty_harness.py` itself. The fixture writes both markers in one write and then blocks on a
line of input; a stage that did not resume past its consumed marker would never fire and the child
would time out. The port passes.

L5 (gap closed): the six `recipe_add` tests named `tty_*` were ported in batch 4 as non-TTY tests
and recorded as a known gap, because the Python harness never drove a terminal. Nine PTY tests now
cover those paths for real: the dependency gate declined and accepted, the `Configure now?` offer
declined, the gate declined without config (install guidance), the dep already present, and the MCP
env offer accepted and declined. Each asserts the observable consequence — exact manifest text, the
env file's contents or its absence — not just that a prompt was drawn.

L6 (caveat recorded): `recipe add` appends the recipe placeholder to the manifest **before** any
prompt, so a declined interactive run does not leave the manifest untouched. The tests pin the exact
placeholder text and assert that no config value, env file or wizard output appears. Treating "no
mutation" as "byte-identical manifest" would have been wrong here.

L7 (census correction): the requirement states `test_init_tui.py` holds 32 cases. Measured it holds
23 in 711 lines; `test_hub_tui.py` holds 15 in 488, matching. Batches 7 and 8 will report the real
numbers.

L8 (evidence, linux verified by execution): the ioctls were first verified only by cross-compilation,
which proves the code type-checks and not that `TIOCSPTLCK`/`TIOCGPTN` work at runtime. Robert asked
for a real check, so the interactive tests were run inside a container:

```
docker run --rm -v <clone>:/src -w /src/.worktrees/suite-go-6-pty \
  -e GOTOOLCHAIN=local -e HOME=/root golang:1.24.13 \
  sh -c 'go test -count=1 ./internal/blackbox/ -run "PTY|TTY|PipedCounterpart" -v'
```

Result: `go version go1.24.13 linux/arm64`, **15 PASS, 0 FAIL, 0 SKIP**, `ok 7.5s`. That covers both
harness tests (`TestPTYSecondMarkerInSameChunkStillFires`, `TestPTYChildGetsAControllingTerminal`) and
all ten `recipe_add` interactive tests on linux. The clone rather than the worktree was mounted so
that `.git` resolves inside the container, and `GOTOOLCHAIN=local` kept the image's own 1.24.13 from
silently fetching a different toolchain.

The platform risk is therefore closed by execution on both targets, not only by compilation.
