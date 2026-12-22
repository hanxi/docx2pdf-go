# Contributing to docx2pdf-go

Thanks for the interest! Issues and pull requests are welcome.

## Quick start

```bash
git clone https://github.com/hanxi/docx2pdf-go.git
cd docx2pdf-go
go test ./...
```

External tools the test suite needs (Linux: `apt-get install poppler-utils`;
macOS: `brew install poppler`):

- `pdftotext` — text-extraction assertions
- `pdfinfo`   — page-count / page-size assertions
- `pdftoppm`  — PNG snapshots for visual review

The [test fonts](internal/verify/testdata/fonts/README.md) are checked in.
Ordinary tests skip Poppler-dependent checks if the tools are missing.
An explicit snapshot run requires all three tools.

```sh
GOLDEN=1 go test -count=1 -run '^TestGoldenSnapshots$' ./internal/verify
```

Each run converts fresh documents into a temporary directory and checks
the full set of page names before comparing pixels. Missing references,
extra pages and deleted cases fail the check. Comparison never writes
references. For a new case, inspect the PDF and PNGs from `TestVerifyAll`,
then update just that case and review the Git diff.

```sh
UPDATE_GOLDEN=1 go test -count=1 -run '^TestGoldenSnapshots$/^999_your_thing$' ./internal/verify
```

The update replaces the selected cases' snapshots and removes their stale
pages only after the selected documents pass their content checks. Review
removed cases separately and delete their obsolete directories from Git.

## Project layout

```
docx2pdf.go              ← public API
cmd/docx2pdf/            ← CLI
internal/docx/           ← OOXML parser (zip → AST)
internal/render/         ← PDF renderer (AST → gopdf calls)
internal/convert/        ← thin orchestrator
internal/verify/         ← test harness; one file per "case batch"
testdata/                ← shared fixtures (font, sample docx)
```

The renderer is split by concern — `pdf.go` for entry points, `page.go`
for headers/footers, `text.go` for the atom-based line breaker, etc.
See the source-layout block in [README.md](README.md#architecture).

## Adding a feature or fixing a bug

The verify harness is the fastest feedback loop. Add a new case to
`internal/verify/verify_test.go` modeled after existing ones:

```go
func caseYourThing() verifyCase {
    return verifyCase{
        name:        "999_your_thing",
        description: "One-line description for the HTML report",
        build: func(t *testing.T, dir string) string {
            return newDocx().Body(`<w:p>…your XML…</w:p>`).Write(t, dir)
        },
        expectText: []string{"distinctive marker"},
        expectPages: 1,
    }
}
```

…then add it to the `cases()` slice and run:

```bash
go test ./internal/verify/ -run 'TestVerifyAll/999_your_thing' -v
```

The test produces a PDF and PNG snapshots under
`internal/verify/out/999_your_thing/` for visual review.

## Before submitting

1. `gofmt -w .` — required, CI rejects on diff
2. `go vet ./...` — required
3. `go test ./... -race` — must pass
4. `staticcheck ./...` — should pass (CI will warn but not fail)
5. `GOLDEN=1 go test -count=1 -run '^TestGoldenSnapshots$' ./internal/verify` — runs in Linux CI

Optional but appreciated:

- Update [README.md](README.md) feature table if you added a new ✅/⚠️
- One regression test per feature/bug

## Commit conventions

Use clear, present-tense subject lines describing the change, not the
task ("Support legacy VML images" rather than "VML"). Body explains the
*why*, especially when fixing a non-obvious bug. Multi-paragraph bodies
are welcome.

## License

By contributing, you agree your contributions are released under the
[MIT License](LICENSE).
