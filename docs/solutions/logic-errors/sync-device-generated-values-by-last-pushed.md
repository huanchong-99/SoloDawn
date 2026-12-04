---
title: Sync device-generated values by remembering what this device last pushed
category: logic-errors
tags: [sync, avatars, multi-device, web]
---

## Problem

A "write when the row differs from mine" sync of values that each browser generates locally (such as canvas JPEG avatar encodings, which differ between desktop Chrome and iPhone Safari) ping-pongs forever between two browsers of the same person. Browser A writes its encoding, the home echoes it, browser B sees a difference and overwrites it with its own encoding, and A overwrites it again indefinitely.

## Root Cause

Comparing only the current row value against the local browser's generated value treats another device's valid encoding of the same source image as stale data that must be overwritten.

## Solution

Track, per row, the exact value this browser last pushed successfully. Skip pushing whenever either the current row already matches or this browser already pushed the same value. When a local fetch fails to produce an avatar, preserve the row's existing avatar rather than overwriting it with none.
