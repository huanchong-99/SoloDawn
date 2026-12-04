---
title: "Keep TMPDIR and GOCACHE outside the module directory when running gremlins"
date: "2026-12-04"
category: "test-failures"
module: "tooling"
problem_type: "workflow_issue"
component: "testing_framework"
symptoms:
  - "gremlins panics during workspace copy or fills the disk with recursive copies"
root_cause: "config_error"
resolution_type: "workflow_improvement"
severity: "medium"
applies_when:
  - "Running gremlins unleash from the Go module root"
tags:
  - "gremlins"
  - "mutation-testing"
  - "tmpdir"
---

# Keep TMPDIR and GOCACHE outside the module directory when running gremlins

## Problem
Running `gremlins unleash` with `TMPDIR` (or `GOCACHE`) pointing inside the Go module directory failed with `panic: error, this is temporary` and wrote ~21 GB into the temp directory.

## Solution
Always set `TMPDIR` and `GOCACHE` to directories outside the module root before invoking `gremlins unleash`.

## Why this works
To isolate mutant builds, `gremlins` copies the module directory into a working copy under `TMPDIR`. We infer that when `TMPDIR` lives inside the module directory, the copy walk descends into its own destination directory; keeping `TMPDIR` and `GOCACHE` outside the module avoids that recursion and prevents cache churn inside the copied tree.
