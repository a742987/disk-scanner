# Golden question set (FR-09)

`scenarios.json` is the machine-readable acceptance corpus for the v1.3
interpretation layer. Each entry maps a normal-person question to the
expected command sequence and the envelope fields that must carry the
answer. `internal/cli/scenarios_test.go` asserts, in CI and without any LLM:

- Q0..Q12 are all present exactly once;
- every `cli` command parses through the real `Parse` function;
- every `required_fields` name is registered in `schema --json`;
- Q7 is a refusal (no action commands) and the SKILL carries the
  read-only/consent wording;
- every no-answer class has a matching “this tool only reports X; Y needs
  Z” clause in SKILL.md.

Human wording is intentionally **not** asserted here. The quarterly LLM
conversation drill archives wording quality separately; this file gates the
deterministic contract only.