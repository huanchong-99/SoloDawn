#!/usr/bin/env python3
"""Run a command and terminate its process group if stdout/stderr stays silent.

Usage:
    python3 idle-timeout.py --idle 240 --kill-after 10 -- <command> [args...]

Exits with the child's exit code on normal termination, or 124 when the child
produces no output on stdout or stderr for --idle seconds. The child runs in a
new session (process group) attached to a non-TTY pipe so interactive progress
spinners stay off and the entire process tree can be signalled cleanly.
"""
from __future__ import annotations

import argparse
import os
import selectors
import signal
import subprocess
import sys
import time


def kill_group(pgid: int, sig: int) -> None:
    try:
        os.killpg(pgid, sig)
    except ProcessLookupError:
        pass


def parse_args(argv: list[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Kill a command's process group after a period with no output."
    )
    parser.add_argument(
        "--idle",
        type=float,
        required=True,
        help="Seconds without stdout/stderr output before sending SIGTERM.",
    )
    parser.add_argument(
        "--kill-after",
        type=float,
        default=10.0,
        help="Seconds to wait after SIGTERM before sending SIGKILL (default: 10).",
    )
    parser.add_argument("command", nargs=argparse.REMAINDER)
    args = parser.parse_args(argv)
    if args.command and args.command[0] == "--":
        args.command = args.command[1:]
    if args.idle <= 0:
        parser.error("--idle must be > 0")
    if args.kill_after < 0:
        parser.error("--kill-after must be >= 0")
    if not args.command:
        parser.error("a command is required after --")
    return args


def main(argv: list[str]) -> int:
    args = parse_args(argv)
    rfd, wfd = os.pipe()
    proc: subprocess.Popen[bytes] | None = None
    sel = selectors.DefaultSelector()
    eof = False
    last_output = time.monotonic()

    def pump(timeout: float) -> bool:
        nonlocal eof, last_output
        if eof:
            if timeout > 0:
                time.sleep(min(timeout, 0.1))
            return False
        if not sel.select(timeout):
            return False
        chunk = os.read(rfd, 4096)
        if not chunk:
            eof = True
            sel.unregister(rfd)
            return False
        sys.stdout.buffer.write(chunk)
        sys.stdout.buffer.flush()
        last_output = time.monotonic()
        return True

    try:
        try:
            proc = subprocess.Popen(
                args.command,
                stdin=subprocess.DEVNULL,
                stdout=wfd,
                stderr=wfd,
                start_new_session=True,
                close_fds=True,
            )
        finally:
            os.close(wfd)

        def forward(signum: int, _frame: object) -> None:
            kill_group(proc.pid, signum)
            raise SystemExit(128 + signum)

        signal.signal(signal.SIGTERM, forward)
        signal.signal(signal.SIGINT, forward)

        sel.register(rfd, selectors.EVENT_READ)
        last_output = time.monotonic()

        while True:
            remaining = args.idle - (time.monotonic() - last_output)
            if remaining <= 0:
                sys.stderr.write(
                    f"idle-timeout: no output for {args.idle:g}s; "
                    f"sending SIGTERM to process group {proc.pid}\n"
                )
                sys.stderr.flush()
                kill_group(proc.pid, signal.SIGTERM)
                deadline = time.monotonic() + args.kill_after
                while proc.poll() is None and time.monotonic() < deadline:
                    pump(min(0.2, max(0.0, deadline - time.monotonic())))
                if proc.poll() is None or not eof:
                    kill_group(proc.pid, signal.SIGKILL)
                proc.wait()
                while not eof and pump(0.05):
                    pass
                return 124

            pump(min(1.0, remaining))
            if proc.poll() is not None:
                while not eof and pump(0.05):
                    pass
                return proc.returncode
    finally:
        sel.close()
        os.close(rfd)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
