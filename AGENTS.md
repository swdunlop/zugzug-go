# zugzug-go

`zugzug-go` is an embeddable Go task runner and lightweight CLI/REPL command framework.

## Knowledge

`concepts/` is an [Open Knowledge Format](concepts/open-knowledge-format.md)
bundle (v0.3): a living record of the architecture, principles, observed
research, and built behavior of this project, **as accepted by a human
reviewer**, and why. Not plans, not speculation.

- **Read it through `concepts`** (`concepts list`, `concepts show <id>`,
  `concepts list -grep <re>`). It shows only concepts with a current human
  verification (`verified` by `human:swdunlop` at or after `generated.at`).
  Reading the rest takes `-unverified`, and what it shows is an unproven
  claim: never cite one as established design or for/against a change. Read
  the concepts a change touches before making it.
- **Write or amend it**: use the `build-concepts` skill. Concepts document
  accepted principles, observed research, and built architecture or
  features—never plans, stubs, `status: draft`, `## Open` sections, or
  `TODO`/`TBD`/`FIXME`. New or meaningfully changed concepts start
  unverified (`concepts pending` lists them); record acceptance with
  `concepts verify -by human:swdunlop <id>...` only on explicit confirmation
  in conversation.
- **Retire dead wood**: use the `prune-concepts` skill. Cut outdated,
  superseded, or defensive ("armor") text with a git-commit prune marker;
  a concept another replaces stays as a `status: deprecated` stub with
  `superseded_by`.
- **Keep it clean**: run `concepts index` and `concepts lint` after any
  change to `concepts/`.
