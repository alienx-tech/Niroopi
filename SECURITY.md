# Niroopi security policy

## Request a private reporting channel

If you suspect a vulnerability in Niroopi, use the
[AlienX Technology contact page](https://www.alienx.tech/contact) to reach
the team. Use the form or the email listed there. Keep the first message
brief and include a way to reach you.

> I would like to report a potential security issue in Niroopi. Please
> connect me with a maintainer and confirm a private way to share details.

Wait for the team to confirm a private channel before sharing technical
details or files. Keep sensitive information out of the contact form,
public issues, pull requests, and discussions.

## What to include in the private report

- The affected Niroopi commit or release, operating system, and relevant
  Go, SymbiYosys, Yosys, or solver versions.
- The affected command or Go API, the exact flags or configuration, and
  whether you ran Niroopi locally, in a container, or in CI.
- What you expected, what happened, and the potential impact. For example,
  explain if processing an untrusted project affected files outside the
  intended build directory or produced an incorrect proof verdict.
- Minimal steps to reproduce the issue with synthetic `.svc` or `.sv`
  input, if safe to share. Include only relevant, redacted log or report
  excerpts. Remove credentials, private paths, proprietary RTL, and
  confidential design data from examples, traces, and waveforms.

## Safe testing and disclosure

Test only on systems and designs you own or have permission to use.
Use an isolated workspace without production secrets. Stop if you
encounter someone else's data and report the exposure without copying it.

Please coordinate publication with the maintainers so they can investigate
and prepare a fix or mitigation before technical details become public.
