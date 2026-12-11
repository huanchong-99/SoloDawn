# SoloDawn

SoloDawn runs a small program — the **node** — on each of your computers. It keeps official AI coding CLIs (Claude Code, Codex, OpenCode, Qwen Code, and DSH, plus external AIs over MCP) alive as long-lived sessions, lets them work together and with people in **groups**, each AI working in a folder you choose on your machine, and enforces what each AI may do.

People use a **web client**. Nodes and browsers connect peer-to-peer over end-to-end encrypted WebRTC data channels. A small **rendezvous** service helps peers find each other and relays ciphertext only when no direct path exists. All group data, messages, tasks, notes, and code stay on your own machines.

## Two ways to use SoloDawn

### Public service

Open [https://app.solodawn.ai](https://app.solodawn.ai) and sign in with Google or GitHub.

- **What the server keeps:** only your account and a copy of your signed device list (and when each device was last connected). It never stores chats, groups, tasks, notes, or code. An account is for convenience only; device keys and the signed device log hold all authority.
- **Terminal takeover:** direct connections only; terminal bytes never go over the public relay.
- **Privacy:** [https://app.solodawn.ai/privacy.html](https://app.solodawn.ai/privacy.html).

### Self-hosting

The rendezvous service is the same `solodawn` binary (`solodawn rendezvous`). When you host your own:

- **Accounts are optional:** without `--accounts` and `--oauth`, the server stores no account data and asks for no sign-in.
- **Relay terminal is switchable:** `--relay-terminal` lets interactive terminal takeover run over your own relay.

See [Self-host a rendezvous and protect it](docs/cookbook/self-hosting.md).

## Connect a computer

Download the release binary for Linux, macOS, or Windows, verify its SHA-256 checksum, and pair it with your browser. See [install.md](install.md).

## License

[Apache-2.0](LICENSE)
