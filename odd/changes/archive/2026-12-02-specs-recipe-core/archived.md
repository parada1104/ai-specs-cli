# archived: specs-recipe-core

- date: 2026-12-02

## domains

### jinna-mcp-recipe

- promotion: e22ab5efee6dc487a739ff9e93885951f170cec0
- modified: Select and verify the provider release

### project-recipe-cache

- promotion: 66dcaf10bc4d5cf8981b02a7efc0a70cab5a822f
- modified: Cache root and key, Cache layout and project surface split, Leftover origin cleanup

### recipe-brief-fragments

- promotion: bb5c19a60dee904b08084abf16dd8fe94ee90288
- modified: workflow_rules of unbound VCS sibling recipes are excluded, [provides.brief] slot in recipe.toml, Two supported fragment forms, {config.KEY} substitution in fragments, Brace escape rule, mcp_descriptions override-fills-gap rule

### recipe-cli

- promotion: 66dcaf10bc4d5cf8981b02a7efc0a70cab5a822f
- modified: Comando recipe list, Comando recipe add, Catálogo resuelto desde el CLI, Integración con recipe-read.py, Idempotencia declarativa, Command recipe init

### recipe-cli-deps

- promotion: bb5c19a60dee904b08084abf16dd8fe94ee90288
- modified: TTY opt-in install for known packages, Install command source is constrained

### recipe-config

- promotion: bb5c19a60dee904b08084abf16dd8fe94ee90288
- modified: Config schema declaration in recipe.toml, Config values in manifest

### recipe-evals

- promotion: 66dcaf10bc4d5cf8981b02a7efc0a70cab5a822f
- modified: Opt-in live execution, Runtime hooks wired for live scenarios

### recipe-manifest-contract

- promotion: bb5c19a60dee904b08084abf16dd8fe94ee90288
- modified: Recipe instance declaration, [brief].render validation, [brief] table scope reduced to project voice, <section>_mode = "replace" suppresses recipe fragments per section, intro and purpose remain project-only in [brief], mcp_descriptions in [brief] are project overrides, Scaffold template [brief] reduced to intro and purpose

### recipe-schema

- promotion: 7892b6e5810b2b735956dbf2cc8dad8707096eae
- modified: Primitive declarations in [provides], ConfigField supports optional validation attribute, [provides.brief] optional slot in recipe.toml, BriefFragment and BriefFragments dataclasses, Validation of [provides.brief] content, Recipe package layout
