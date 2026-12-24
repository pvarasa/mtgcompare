#!/usr/bin/env bash
# Bench harness: hits /search on both servers under the same load,
# samples RSS of each server process during the run.
set -euo pipefail

HEY=${HEY:-$HOME/go/bin/hey}
PY_PORT=8001
GO_PORT=8002
URL_PATH="/search?card=Force%20of%20Will"
CONCURRENCY=${CONCURRENCY:-50}
DURATION=${DURATION:-30s}
OUT=bench/results
mkdir -p "$OUT"

# RSS sampler: every 250ms, sum RSS (kB) for all matching processes.
sample_rss() {
  local pattern=$1 outfile=$2 stop=$3
  : > "$outfile"
  while [ ! -f "$stop" ]; do
    sum=$(ps -eo rss,cmd --no-headers | grep -F "$pattern" | grep -v grep | awk '{s+=$1} END {print s+0}')
    echo "$(date +%s.%N) $sum" >> "$outfile"
    sleep 0.25
  done
}

run_one() {
  local label=$1 port=$2 pattern=$3
  local stop="/tmp/bench-stop-$label"
  rm -f "$stop"
  echo ">>> warmup $label"
  $HEY -n 100 -c 10 "http://127.0.0.1:$port$URL_PATH" >/dev/null
  echo ">>> sampling RSS for '$pattern'"
  sample_rss "$pattern" "$OUT/$label.rss" "$stop" &
  local rss_pid=$!
  echo ">>> bench $label (c=$CONCURRENCY, d=$DURATION)"
  $HEY -z "$DURATION" -c "$CONCURRENCY" "http://127.0.0.1:$port$URL_PATH" > "$OUT/$label.hey"
  touch "$stop"
  wait $rss_pid 2>/dev/null || true
  echo ">>> done $label"
}

run_one python $PY_PORT "bench.python_app:app"
sleep 2
run_one go $GO_PORT "bench/goport"

echo
echo "=== RESULTS ==="
echo "--- python hey ---"
grep -E "Total:|Requests/sec|Latency distribution|10%|50%|95%|99%" "$OUT/python.hey" | head -20
echo
echo "--- go hey ---"
grep -E "Total:|Requests/sec|Latency distribution|10%|50%|95%|99%" "$OUT/go.hey" | head -20
echo
echo "--- RSS (kB), peak / mean ---"
python3 - <<PY
for label in ("python", "go"):
    samples = []
    with open(f"$OUT/{label}.rss") as f:
        for line in f:
            parts = line.split()
            if len(parts) == 2:
                samples.append(int(parts[1]))
    if not samples:
        print(f"{label}: no samples")
        continue
    peak = max(samples)
    mean = sum(samples) / len(samples)
    print(f"{label}: peak={peak/1024:.1f} MiB  mean={mean/1024:.1f} MiB  samples={len(samples)}")
PY
