# Contributing to Niroopi

Thanks for helping improve Niroopi! You can start with a question, a bug
report, a clearer explanation, a new example, or a code change.

## Report an issue

Search [existing issues](https://github.com/alienx-tech/Niroopi/issues)
for a similar report. If you find one, add any new details there. Otherwise,
open an issue with a short title and the behavior you expected and observed.
For a bug, include the command, a minimal shareable `.svc` or `.sv` example,
the relevant output, your OS, and `go version`. For proof failures, include
the formal tool versions too. Remove confidential RTL, credentials, and
private paths before sharing logs or waveforms.

## Create a branch

If forking is enabled for your account, click **Fork** on the
[Niroopi repository](https://github.com/alienx-tech/Niroopi). Replace
`YOUR-USERNAME` with the owner of your fork and choose a descriptive branch name.

```sh
git clone https://github.com/YOUR-USERNAME/Niroopi.git
cd Niroopi
git switch -c improve-fifo-example main
```

If you have write access and use a shared checkout, start your branch
from the latest `main` in that checkout instead.

## Build and try the demo

Install Go 1.26 or later. From the repository root, run the following commands.

```sh
go build -o bin/niroopi ./cmd/niroopi
bin/niroopi check examples/demo
bin/niroopi lower examples/demo
```

The demo includes `fifo`, `mul8`, and `stream_buffer`. The first command
after the build checks the contracts. The second generates SystemVerilog
and proof tasks in `examples/demo/niroopi_build/`. A report showing
`NOT RUN` is expected here because `lower` does not run proofs.

## Test your changes

Add a regression test for a bug fix or an example for a new feature.
Run the fast checks from the repository root.

```sh
gofmt -l .
go test ./...
go vet ./...
```

Format any changed Go files listed by `gofmt` with `gofmt -w path/to/file.go`.
The fast tests use a fake SymbiYosys runner. To check real proofs, follow
[Setup](README.md#setup) and run these commands with a compatible `sby`,
Yosys, ABC, and Z3 on your PATH.

```sh
bin/niroopi compile examples/demo
go test -v -count=1 -tags formal ./internal/project/
```

Look for skipped tests in the verbose output. The formal tests skip when
`sby` is missing. They also check that the intentionally broken examples
fail as expected.

## Open a pull request

1. Review `git status --short` and `git diff`. Leave binaries, generated
   build directories, and waveforms out of your commit.
2. Stage the files you changed with `git add <paths>`, review
   `git diff --cached`, and commit with a short summary.
3. Push your branch with `git push -u origin HEAD`.
4. Open a pull request against `alienx-tech/Niroopi` on `main`. Explain the
   problem and your change, link related issues, and list the checks you ran.
   Mention any skipped proofs or checks you could not run.
