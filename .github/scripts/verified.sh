#!/bin/sh
# Says whether a commit of rebuild is verified: each workflow listed below finished its newest run
# on rebuild for that commit with success (push, rerun, or --ref rebuild dispatch; pull-request
# runs do not count). It only reads. The release workflow runs it on the tagged commit; whoever
# merges or tags runs it by hand.
#
#   verified.sh [--wait] [<commit>]      the default commit is the head of rebuild
#
# Exit status: 0 verified. 1 a job ran and failed. 2 not verified yet: a run is missing, is still
# going, or holds jobs that did not finish (no runner came, or the run was cancelled); the line
# under it gives the command that runs them. --wait looks again every minute, for at most 90
# minutes, while a run is still going.
set -eu
repo=${GITHUB_REPOSITORY:-huanchong-99/SoloDawn}
workflows='Backend
Browser end-to-end
Browser vectors
Apple WebKit
Service smoke
macOS app'
# The jobs of backend.yml that only repeat the result of the jobs they need. They fail when one of
# those was cancelled, which is not a failed test.
summaries='["acceptance-race", "test (macos-latest)", "test (windows-latest)"]'

gh_api() {
  _gh_attempt=1
  while :; do
    if _gh_out=$(gh api "$@"); then
      printf '%s\n' "$_gh_out"
      return 0
    fi
    if [ "$_gh_attempt" -ge 3 ]; then
      printf 'verified.sh: gh api failed after 3 attempts: %s\n' "${1:-}" >&2
      exit 2
    fi
    _gh_attempt=$((_gh_attempt + 1))
    sleep 2
  done
}

wait=false
if [ "${1:-}" = --wait ]; then wait=true; shift; fi
sha=$(gh_api "repos/$repo/commits/${1:-rebuild}" --jq .sha)
minutes=0

verdict() {
  runs=$(gh_api "repos/$repo/actions/runs?branch=rebuild&head_sha=$sha&per_page=100" \
    --jq '[.workflow_runs[] | {id, name, status, conclusion, created_at, html_url}]')
  failed=false going=false unrun=false
  while IFS= read -r wf; do
    run=$(printf '%s' "$runs" | jq -c --arg wf "$wf" '[.[] | select(.name == $wf)] | sort_by(.created_at) | last')
    id=$(printf '%s' "$run" | jq -r '.id?')
    url=$(printf '%s' "$run" | jq -r '.html_url?')
    if [ "$run" = null ]; then
      printf '%-20s missing\n' "$wf"
      # A run normally appears within seconds of the push; --wait gives it three minutes.
      if [ "$minutes" -lt 3 ]; then going=true; else unrun=true; fi
    elif [ "$(printf '%s' "$run" | jq -r .status)" != completed ]; then
      printf '%-20s running   %s\n' "$wf" "$url"; going=true
    elif [ "$(printf '%s' "$run" | jq -r .conclusion)" = success ]; then
      printf '%-20s ok\n' "$wf"
    else
      jobs=$(gh_api "repos/$repo/actions/runs/$id/jobs?per_page=100" \
        --jq '[.jobs[] | select(.conclusion != "success" and .conclusion != "skipped") | {name, conclusion}]')
      real=$(printf '%s' "$jobs" | jq --argjson s "$summaries" \
        '[.[] | select(.conclusion == "failure") | .name as $n | select($s | index($n) | not)] | length')
      if [ "$real" -gt 0 ]; then
        printf '%-20s FAILED    %s\n' "$wf" "$url"; failed=true
        printf '%s' "$jobs" | jq -r '.[] | "    \(.conclusion)  \(.name)"'
      else
        printf '%-20s not run   %s\n' "$wf" "$url"; unrun=true
        printf '%s' "$jobs" | jq -r '.[] | select(.conclusion == "cancelled") | "    did not finish  \(.name)"'
        if [ "$(printf '%s' "$jobs" | jq length)" -gt 0 ]; then
          echo "    to run them: gh run rerun --repo $repo $id --failed"
        else
          echo "    cancelled before a job started; to run it: gh run rerun --repo $repo $id"
        fi
      fi
    fi
  done <<LIST
$workflows
LIST
  if $failed; then
    vstatus=1
  elif $going; then
    vstatus=3
  elif $unrun; then
    vstatus=2
  else
    vstatus=0
  fi
}

while :; do
  echo "$sha"
  vstatus=0
  verdict
  if [ "$vstatus" = 3 ] && $wait && [ "$minutes" -lt 90 ]; then
    minutes=$((minutes + 1))
    sleep 60
    echo
    continue
  fi
  case "$vstatus" in
    0) echo verified ;;
    1) echo 'not verified: a job failed' ;;
    *) vstatus=2; echo 'not verified yet' ;;
  esac
  exit "$vstatus"
done
