#!/bin/sh
set -eu

if [ "$#" -lt 1 ]; then
  echo "usage: timeline.sh <transcript.jsonl>" >&2
  exit 2
fi

file="$1"
if [ ! -f "$file" ]; then
  echo "error: file not found: $file" >&2
  exit 2
fi

awk -v fname="$file" '
function extract(line, key,    pat, s, idx, rest, val) {
  pat = "\"" key "\"[[:space:]]*:[[:space:]]*"
  if (match(line, pat)) {
    rest = substr(line, RSTART + RLENGTH)
    if (substr(rest, 1, 1) == "\"") {
      rest = substr(rest, 2)
      idx = index(rest, "\"")
      if (idx > 0) return substr(rest, 1, idx - 1)
    } else {
      match(rest, /^[^,}\t ]+/)
      if (RLENGTH > 0) return substr(rest, RSTART, RLENGTH)
    }
  }
  return ""
}
BEGIN {
  n = 0
  bad = 0
}
/^[[:space:]]*$/ { next }
{
  n++
  ts = extract($0, "ts")
  if (ts == "" || ts !~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T/) {
    printf("%s:%d: INVALID timestamp\n", fname, NR) > "/dev/stderr"
    bad = 1
    exit 2
  }
  ev_line[n] = NR
  ev_ts[n] = ts
  ev_type[n] = extract($0, "type")
  ev_tool[n] = extract($0, "tool")
  ev_strat[n] = extract($0, "strategy")
  ev_status[n] = extract($0, "status")
  ev_err[n] = extract($0, "error")
  ev_tok[n] = extract($0, "tokens") + 0
  ev_ver[n] = extract($0, "verified")
}
END {
  if (bad != 0) exit 2
  if (n == 0) {
    printf("%s:1: empty transcript\n", fname) > "/dev/stderr"
    exit 2
  }
  findings = 0

  # Compute token median
  m = 0
  for (i = 1; i <= n; i++) {
    if (ev_tok[i] > 0) {
      m++
      toks[m] = ev_tok[i]
    }
  }
  for (i = 1; i <= m; i++) {
    for (j = i + 1; j <= m; j++) {
      if (toks[i] > toks[j]) {
        tmp = toks[i]; toks[i] = toks[j]; toks[j] = tmp
      }
    }
  }
  med = 0
  if (m > 0) {
    if (m % 2 == 1) med = toks[(m + 1) / 2]
    else med = (toks[m / 2] + toks[m / 2 + 1]) / 2.0
  }

  # SK031-R01: repeated error > 3 times
  last_err = ""
  last_strat = ""
  cnt = 0
  fired = 0
  for (i = 1; i <= n; i++) {
    if (ev_err[i] != "") {
      st = ev_strat[i]
      if (st == "") st = ev_tool[i]
      if (ev_err[i] == last_err && st == last_strat) {
        cnt++
        if (cnt > 3 && fired == 0) {
          printf("%s:%d: SK031-R01 repeated error %s without strategy change\n", fname, ev_line[i], ev_err[i])
          findings++
          fired = 1
        }
      } else {
        last_err = ev_err[i]
        last_strat = st
        cnt = 1
        fired = 0
      }
    } else {
      last_err = ""
      last_strat = ""
      cnt = 0
      fired = 0
    }
  }

  # SK031-R02: token spike > 5x median
  if (med > 0) {
    for (i = 1; i <= n; i++) {
      if (ev_tok[i] > 5 * med) {
        printf("%s:%d: SK031-R02 token spike %d exceeds 5x median\n", fname, ev_line[i], ev_tok[i])
        findings++
      }
    }
  }

  # SK031-R03: ignored tool error
  for (i = 1; i < n; i++) {
    if ((ev_type[i] == "tool" || ev_tool[i] != "") && (ev_err[i] != "" || ev_status[i] == "error")) {
      nx = ev_type[i + 1]
      if (nx != "retry" && nx != "fallback" && nx != "error_handler" && nx != "abort" && nx != "verify" && ev_tool[i + 1] != ev_tool[i]) {
        printf("%s:%d: SK031-R03 tool error ignored as flow continued\n", fname, ev_line[i + 1])
        findings++
      }
    }
  }

  # SK031-R05: final without verification
  has_ver = 0
  for (i = 1; i <= n; i++) {
    if (ev_type[i] == "verify" || ev_ver[i] == "true") has_ver = 1
    if (ev_type[i] == "final" && has_ver == 0 && ev_ver[i] != "true") {
      printf("%s:%d: SK031-R05 final response without verification evidence\n", fname, ev_line[i])
      findings++
    }
  }

  if (findings > 0) exit 1
  exit 0
}
' "$file"
