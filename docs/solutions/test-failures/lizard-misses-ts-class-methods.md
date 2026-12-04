---
title: lizard misses TypeScript class methods with #private or async members
category: test-failures
tags: [lizard, complexity, crap, typescript]
---

## Problem

`lizard` (including 1.24.1) fails to parse methods inside TypeScript classes that contain `#private` fields/methods or `async` members. Running `lizard -C 6` on such a file reports zero warnings even when class methods exceed the cyclomatic complexity limit of 6.

## Root Cause

lizard's TypeScript/JavaScript tokenizer loses class-body structure when encountering ES `#private` identifiers or `async` class methods, so those methods are omitted from its function table altogether.

## Solution

When measuring complexity on a TypeScript class file, extract each class method's body into a standalone plain function (stripping `#` from private identifiers and converting method headers to `function name(...)`) and run `lizard 1.24.1 -C 6` on the extracted file. Do not treat a clean whole-file `lizard` run as proof that class methods are within limits.
