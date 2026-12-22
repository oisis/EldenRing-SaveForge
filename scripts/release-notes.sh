#!/usr/bin/env bash
# Prints the GitHub Release text for one version: the change titles from
# docs/CHANGELOG.md as a list and a link to the full section.
# Usage: scripts/release-notes.sh <version> <changelog file> <repository URL>
set -euo pipefail

awk -v version="$1" -v repo="$3" '
  function add(list, title) {
    return list "- " toupper(substr(title, 1, 1)) substr(title, 2) "\n"
  }
  function group(name, list) {
    if (list != "") printf "### %s\n\n%s\n", name, list
  }
  BEGIN {
    target = "## [" version "]"
  }
  $0 == target || index($0, target " - ") == 1 {
    found = 1
    # Same rule as GitHub heading anchors.
    anchor = tolower(substr($0, 4))
    gsub(/[^a-z0-9 _-]/, "", anchor)
    gsub(/ /, "-", anchor)
    next
  }
  found && /^## \[/ {
    exit
  }
  found && /^### / {
    title = substr($0, 5)
    type = ""
    if (match(title, /^[a-z]+(\([^)]*\))?: /)) {
      type = area = substr(title, 1, RLENGTH - 2)
      title = substr(title, RLENGTH + 1)
      sub(/\(.*/, "", type)
      if (sub(/^[a-z]+\(/, "", area)) {
        sub(/\)$/, "", area)
        if (area == "ui") area = "UI"
        if (area == "db") area = "database"
        title = area ": " title
      }
    }
    if (type == "feat" || type == "data") added = add(added, title)
    else if (type == "fix") fixed = add(fixed, title)
    else other = add(other, title)
  }
  END {
    if (!found) {
      print "Missing changelog section for version " version > "/dev/stderr"
      exit 1
    }
    if (added fixed other == "") {
      print "Changelog section for version " version " has no \"### \" titles" > "/dev/stderr"
      exit 1
    }
    group("New", added)
    group("Fixed", fixed)
    group("Other changes", other)
    printf "[Full changelog](%s/blob/v%s/docs/CHANGELOG.md#%s)\n", repo, version, anchor
  }
' "$2"
