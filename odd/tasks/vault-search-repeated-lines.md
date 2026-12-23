# ODD Tasks: vault-search-repeated-lines

- **Branch:** `epic/host-deps-sin-direnv` (one commit, reviewed in #826)
- **Trello:** https://trello.com/c/h7kgrvSV (`h7kgrvSV`)

## Specs
- S1: "Search en internal/obsidian/vault.go repite una línea cuando dos palabras de la consulta caen en ella."

## Tasks
- [x] T1 (S1) `Search` drops repeated lines, with its test

## Log
- L1: Measured on Obsidian 1.15.1 (container, synthetic vault): `search:context` prints the whole line, with its note and number, once per match, also when one word repeats. Two lines with the same text keep different numbers, so removing exact repeats loses nothing.
