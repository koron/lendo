# lendo - Design Document

## 1. Overview and Purpose

`lendo` is a CLI tool that temporarily grants a specified user permission to run a specified executable via `sudo`, and automatically revokes the permission as soon as any of the following conditions is met:

- The allowed execution count (`-limit`) is reached
- The timeout duration (`-timeout`) elapses
- The process exits

### Primary Use Cases

- **Approval and temporary lending in AI-assisted workflows:** Acts as a human-in-the-loop gate where a human reviews and decides whether to run a temporary `sudo` grant command proposed by an AI.
- **General-purpose temporary `sudo` grants:** Operates as a standalone tool to temporarily lend `sudo` privileges to another user or process without coupling to a specific workflow or tool.

---

## 2. CLI Specification

The CLI is designed so that a human reading the command can grasp its intent naturally, while tools that generate commands (such as AI agents or wrappers) can construct it cleanly.

```text
lendo [-runas <user>] [-limit <count>] [-timeout <duration>] <target-user> <command-path>
```

### Required Arguments (Positional)

* `<target-user>`: Target username temporarily permitted to run `sudo` (e.g., `ai-audit`).
* `<command-path>`: **Full path** to the command to permit (e.g., `/usr/sbin/service`).
* Mechanically verified to exist and be executable.
* Judgment on whether the command itself is appropriate or safe is left to the human executing `lendo` (no preset restrictions or automated policy judgments on command intent).

### Option Flags

Short single-letter aliases are intentionally omitted in favor of explicit, readable flag names.

* `-runas <user>`: Target user to run as (default: `root`).
* `-limit <count>`: Maximum number of allowed executions (default: `1`). Defaults to single-use to fail safe.
* `-timeout <duration>`: Relative expiration duration (default: `100s`). Accepts `time.ParseDuration` format (e.g., `100s`, `3m`). Acts as a fail-safe if the granted command is never executed.

---

## 3. Lifecycle and Expiration

Writing the temporary rule, monitoring execution, and removing the rule are all handled within **a single process**.

1. **Validation and Rule Installation**

    * Validate arguments and `<command-path>` (full path and executable file).
    * Generate a temporary `sudoers` rule and install it only after syntax verification via `visudo -cf`.

2. **Execution Monitoring and Waiting**

    * Monitor system logs to detect `sudo` executions of `<command-path>` by `<target-user>` and decrement the remaining count.
    * Concurrently wait for `-timeout` expiration or termination signals (e.g., `SIGINT`, `SIGTERM`).

3. **Expiration and Cleanup**

    * Remove the temporary rule and exit as soon as either the `-limit` execution count is reached or `-timeout` elapses (whichever comes first).
    * Also remove the temporary rule during process shutdown (including signal handling or interruption).
    * Account for expiration tracking or cleanup to recover leftover files if the process is abruptly terminated (e.g., `SIGKILL` or reboot).

---

## 4. Non-Goals and Design Principles

* **No automated judgment of command appropriateness:** Whether granting a command makes sense is judged by a human operator. The tool focuses on executable checks and `sudoers` syntax validity.
* **Readable name and clear flags:** Favor a name and flags that let a human reader immediately tell who is granted what, as whom, how many times, and for how long.
* **Execution counting via log monitoring:** Track executions by monitoring `sudo` logs rather than wrapping target commands.
