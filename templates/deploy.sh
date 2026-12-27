#!/bin/sh
# Start a new image. If it does not become healthy, go back to the one that was running.
# Usage: ./deploy.sh IMAGE      (next to compose.yaml, on the server)
set -eu
cd "$(dirname "$0")"
new=${1:?name the image to start}
old=$(cat .image 2>/dev/null || true)

start() {
  IMAGE=$1 docker compose up --detach --no-build --wait --wait-timeout "${WAIT:-60}" || return 1
  # Ask again: when the time runs out, "up --wait" can still report success.
  [ "$(IMAGE=$1 docker compose ps --format '{{.Health}}' app)" = healthy ]
}

if start "$new"; then
  echo "$new" > .image
  echo "running $new"
  exit 0
fi

echo "$new did not become healthy" >&2
IMAGE=$new docker compose logs --tail 20 app >&2 || true
if [ -n "$old" ] && start "$old"; then
  echo "went back to $old" >&2
fi
exit 1
