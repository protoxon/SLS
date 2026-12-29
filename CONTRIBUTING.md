# Contributing to SLS

SLS is a community project. Bug fixes, features, software configurations, and clearer explanations of how something works are all welcome.

This repository contains the controller, daemon, and CLI. Related projects such as S4J and vSLS live in their own repositories. For install and usage docs, see the [SLS documentation](https://protoxon.github.io/sls-docs/).

## Before you start

If you are planning a larger change, please talk it through first. Open an issue, start a [GitHub Discussion](https://github.com/protoxon/SLS/discussions), or ask on [Discord](https://discord.com/invite/BrH8GtyGSh). That saves time if the work overlaps with something already in progress, or if the approach needs to change. Smaller fixes can be discussed on the pull request itself.

## Reporting bugs

Search the [issue tracker](https://github.com/protoxon/SLS/issues) before opening a new report. If the problem is already there, add what you found so the thread stays in one place.

When you do open an issue, include enough detail for someone else to reproduce it: what you ran, what you expected, what actually happened, and the SLS version or commit. Logs, config snippets, and a small Blueprint or software file help a lot. Leave out secrets such as tokens and passwords.

## Suggesting features

Feature ideas and general questions belong in [GitHub Discussions](https://github.com/protoxon/SLS/discussions). Describe the problem you are trying to solve, how you think it might work, and any tradeoffs you already see. If the idea turns into tracked work, it can move to an issue from there.

## Pull requests

Fork the repository and create a branch for your change. Names like `fix/...` or `feature/...` are fine. Keep the change focused on one topic, since unrelated cleanup makes review harder.

Match the style of the surrounding code, and run `gofmt` on Go files you touch. Add or update tests when the change affects behavior, then run `go test ./...` before you open the pull request.

Open the pull request against `main`. Summarize what changed and why, and link any related issues. Proofread the description and the diff yourself, and fix typos or leftover debug code before asking for review.

## Development

SLS is a single Go module and needs Go 1.27.2 or newer.

```
make sls
make test
```

`make sls` builds the `sls` binary. `make test` runs `go test ./...`.

To try a local stack, `sls run -dev` starts the controller and a daemon together. That path needs Linux, Docker, and `CAP_SYS_ADMIN`. Overlay and filesystem tests may skip when the environment cannot create the mounts they need.

Official software definitions live in `software/` and are compiled into Controller. Controller loads `paper` and `spigot` from that binary. The software directory is for custom definitions under a new software id. If you add or change an official file, keep it consistent with the existing files and the [software configuration docs](https://protoxon.github.io/sls-docs/guide/software-configurations/introduction.html). Rebuild Controller after editing official YAML.

## Contact

You can find us in a couple of places. GitHub is the right home for bugs and pull requests. Use [GitHub Discussions](https://github.com/protoxon/SLS/discussions) for feature requests, general questions, and help with the software.

You can also find us on [Discord](https://discord.com/invite/BrH8GtyGSh).

---

## AI-assisted contributions
AI and LLMs are awesome, they can truly 10x your productivity, help explore a large codebase, help with large changes, and write lots of test coverage. That said, they do not replace your responsibility for the result and output of an LLM tool.

- Please keep the conversation in your own voice. Review, rewrite generated code comments, issue reports, and pull requests descriptions so they reflect the intent of what you mean.
- Keep ownership of the of all decisions made, you have to understand every change, and you must verify the behavior with appropriate test coverage at the bare minimum, your code should reflect the style of the codebase.
- Do not copy paste LLM output verbatim into the codebase and expect a contribution, you will treat generated output as a draft, and you, the human, are expected to check it's claims, adapt it to the repository, and remove anything that you yourself cannot justify. Issues that are entirely unreviewed LLM output will be closed without review.
- AI-assisted contributions follow the same standards for quality, correctness, testing, etc as any other contribution.

## Contributor License Agreement (CLA)

By submitting a pull request, issue, or any other contribution to this
repository, you agree to the terms of the
**Individual Contributor License Agreement (ICLA)** found in
[`icla.txt`](./icla.txt).
