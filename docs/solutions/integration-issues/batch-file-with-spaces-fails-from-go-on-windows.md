---
title: "A .cmd file started from Go fails when both its path and an argument hold a space"
date: "2026-12-16"
category: "integration-issues"
module: "host"
problem_type: integration_issue
component: "cli_driver"
symptoms:
  - "A CLI found by the full path of its .cmd file answers --version, and every start with a file path as an argument ends at once with EOF"
  - "cmd.exe prints that 'C:\\Users\\...\\DeepSeek' is not recognized, the path cut at its first space"
root_cause: "wrong_api"
resolution_type: code_fix
severity: high
applies_when:
  - "A driver starts a CLI on Windows by the full path of a `.cmd` or `.bat` file"
  - "A CLI is found on Windows and answers `--version`, but ends at once when it is given a file path"
tags:
  - "windows"
  - "exec"
  - "quoting"
  - "dsh"
---

# A .cmd file started from Go fails when both its path and an argument hold a space

## Symptom

On a Windows runner the DSH desktop app was found in `...\Programs\DeepSeek Harness\...\dsh.cmd` and answered `--version`. Every real start, which also passes a patch file below a folder with a space in its name, ended at once: the driver read `EOF` and the model list was empty.

## Cause

Windows runs a batch file through `cmd.exe /c <command line>`. When that line begins with a quote and holds more than two, `cmd.exe` takes off the first and the last one. Go quotes the path and every argument with a space and adds nothing around them (golang/go#17149, open), so `"C:\a b\x.cmd" --patch "C:\c d\p.yml"` is read as a program named `C:\a`. With a space in only one of the two there are two quotes and nothing is taken off. That is why `--version` worked, and why the CLIs found on `PATH` by a bare name never showed it.

## Solution

`batchCommandLine` (`internal/host/command_windows.go`) gives a `.cmd` a command line with one more pair of quotes around the whole, which is the pair that `cmd.exe` takes off. `TestBatchFileStartsWithSpacesInItsPathAndArguments` runs such a file on Windows.

## Prevention

- A check with `--version` does not prove that a CLI starts. Start it with the arguments of a real session, from a folder with a space and a non-ASCII character in its name.
- Print the last line of a CLI's error output where its answer ends early. `cmd.exe` had said what was wrong; `EOF` hid it.
