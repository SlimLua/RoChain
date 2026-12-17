# Contributing to RoChain

Start with a behavior you can reproduce on synthetic accounts. Good first contributions include a smaller reproduction of a retry failure, a clearer SDK example or a fix for an unusual custody transition.

## Run locally

Use Windows x64 and PowerShell 7.2+ with curl.exe and tar.exe.

```powershell
.\rochain.ps1 demo
.\rochain.ps1 dev
```

Run the demo first. The development server starts a fresh database. For changes to Explorer, also follow the [local walkthrough](docs/owner-dashboard.md) and check the narrow screen layout.

## Before opening a pull request

- Explain the observed behavior, expected result and smallest way to reproduce it.
- Include reproduction steps for changed behavior. For writes, cover a repeated request and a rejected request. Check ownership, balances and audit events after both.
- Keep authoritative decisions in server code. Keep credentials out of client modules, examples and screenshots.
- Add a new numbered migration for schema changes. Existing SQL files are checksummed.
- Format changed Go files with gofmt. Update the SDK or API documentation when the contract changes.
- List commands run and any untested environments. Use [private reporting](SECURITY.md) for vulnerabilities.

Contributions are licensed under the repository's [MIT license](LICENSE).
