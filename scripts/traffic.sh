#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${1:-http://localhost:8080}"
DURATION="${2:-60}"
INTERVAL="${3:-0.1}"

echo "🚀 Generating traffic against $BASE_URL for ${DURATION}s (interval: ${INTERVAL}s)"

END=$(($(date +%s) + DURATION))
REQUESTS=0

while [ "$(date +%s)" -lt "$END" ]; do
  ROUTE=$((RANDOM % 4))

  case $ROUTE in
    0)
      curl -s "$BASE_URL/health" > /dev/null
      ;;
    1)
      NAMES=("alice" "bob" "charlie" "diana" "eve")
      NAME=${NAMES[$((RANDOM % ${#NAMES[@]}))]}
      curl -s "$BASE_URL/hello?name=$NAME&user_id=user-$((RANDOM % 100))" > /dev/null
      ;;
    2)
      curl -s "$BASE_URL/slow" > /dev/null
      ;;
    3)
      curl -s "$BASE_URL/error" > /dev/null
      ;;
  esac

  REQUESTS=$((REQUESTS + 1))
  sleep "$INTERVAL"
done

echo "✅ Done — sent $REQUESTS requests in ${DURATION}s"
