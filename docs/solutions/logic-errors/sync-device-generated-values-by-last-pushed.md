---
title: "Sync device-generated values by remembering what this device last pushed"
date: "2026-12-04"
category: "logic-errors"
module: "web"
problem_type: "logic_error"
component: "frontend"
symptoms:
  - "Two browsers of the same person with different canvas JPEG avatar encodings overwrote each other's avatar in an endless loop"
root_cause: "logic_error"
resolution_type: "code_fix"
severity: "medium"
applies_when:
  - "Syncing locally encoded or device-generated values (such as canvas JPEG avatars) across multiple browsers of the same person"
tags:
  - "sync"
  - "avatars"
  - "multi-device"
  - "web"
---

# Sync device-generated values by remembering what this device last pushed

## Problem

A "write when the row differs from mine" sync of values that each browser generates locally (such as canvas JPEG avatar encodings, which differ between desktop Chrome and iPhone Safari) ping-pongs forever between two browsers of the same person. Browser A writes its encoding, the home echoes it, browser B sees a difference and overwrites it with its own encoding, and A overwrites it again indefinitely.

## Root Cause

Comparing only the current row value against the local browser's generated value treats another device's valid encoding of the same source image as stale data that must be overwritten.

## Solution

Track, per row, the exact value this browser last pushed successfully. Skip pushing whenever either the current row already matches or this browser already pushed the same value. When a local fetch fails to produce an avatar, preserve the row's existing avatar rather than overwriting it with none.
