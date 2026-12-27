#!/bin/sh
# Generate the files for an example app, build it, start it, then ship a broken version and watch it go back.
set -eu
app=$(cd "$(dirname "$0")/$1" && pwd)
work=$(mktemp -d)
cp -R "$app/." "$work"
"${SHIPCRADLE:-shipcradle}" init "$work"
"${SHIPCRADLE:-shipcradle}" lint "$work/Dockerfile"
cd "$work"

echo "--- test and build"
docker build --quiet --target test . > /dev/null
docker build --quiet --tag demo:1 . > /dev/null

echo "--- ship version 1"
./deploy.sh demo:1 2> /dev/null
curl --silent --fail localhost:8000/ && echo
echo "user id: $(docker compose exec app id -u)"
if docker compose exec app touch /app/x 2> /dev/null; then echo "the disk should be read-only"; exit 1; fi

echo "--- ship version 2, which never becomes healthy"
printf 'FROM demo:1\nCMD ["sleep", "1000"]\n' | docker build --quiet --tag demo:2 - > /dev/null
if WAIT=15 ./deploy.sh demo:2 2> log; then echo "this should have failed"; exit 1; fi
grep -E '^(demo|went)' log
curl --silent --fail --retry 5 --retry-connrefused localhost:8000/ && echo

seconds=$(date +%s)
docker compose down --timeout 9 2> /dev/null
echo "stopped after $(($(date +%s) - seconds)) s"
