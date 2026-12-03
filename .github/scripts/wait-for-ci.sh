#!/usr/bin/env bash
# Waits for a successful ci.yml run on a commit. Usage: wait-for-ci.sh <sha>
# Needs GH_TOKEN and GH_REPO in the environment.
set -u
sha=$1
for _ in $(seq 80); do
	runs=$(gh run list --workflow ci.yml --commit "$sha" --json status,conclusion --jq '.[] | "\(.status) \(.conclusion)"') || runs= # a transient gh error keeps waiting
	if grep -q '^completed success$' <<<"$runs"; then
		echo "CI passed for $sha"
		exit 0
	fi
	if [ -n "$runs" ] && ! grep -qv '^completed ' <<<"$runs"; then
		echo "::error::CI finished for $sha without a success:"
		echo "$runs"
		exit 1
	fi
	echo "Waiting for CI on $sha (${runs:-no run yet})"
	sleep 30
done
echo "::error::no successful CI run for $sha after 40 minutes"
exit 1
