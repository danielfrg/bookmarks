#!/usr/bin/env bash
# Runs the image the way it is deployed (read-only root, one data volume) and checks that the
# app, the API, the queue worker and MCP work, and that the data survives a restart.
set -euo pipefail
image_ref=${1:?usage: container-smoke.sh IMAGE}
smoke_dir=$(mktemp -d)
smoke_suffix=$(basename "$smoke_dir" | tr -cd '[:alnum:]')
server_name="bookmarks-smoke-$smoke_suffix"
data_volume="bookmarks-smoke-$smoke_suffix-data"
cleanup() {
  docker rm -f "$server_name" >/dev/null 2>&1 || true
  docker volume rm "$data_volume" >/dev/null 2>&1 || true
  rm -rf "$smoke_dir"
}
trap cleanup EXIT

[[ $(docker image inspect "$image_ref" --format '{{.Config.User}}') == 65532:65532 ]]
app_key=$(docker run --rm "$image_ref" key:generate --show)
[[ $app_key == base64:* ]]
docker volume create "$data_volume" >/dev/null

start_server() {
  local listen_port
  listen_port=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()')
  base="http://127.0.0.1:$listen_port"
  docker run -d --name "$server_name" --read-only --tmpfs /tmp \
    -p "127.0.0.1:$listen_port:8080" -v "$data_volume:/data" \
    -e "APP_KEY=$app_key" -e "APP_URL=https://bookmarks.example.com" \
    -e "BOOKMARKS_TRUSTED_HOSTS=public.example.net" "$image_ref" >/dev/null
  for _ in {1..100}; do
    if curl --fail --silent "$base/readyz" >/dev/null; then return; fi
    sleep .2
  done
  docker logs "$server_name"
  return 1
}
request() {
  curl --fail --silent -H "Authorization: Bearer $api_token" "$@"
}
status() {
  curl --silent -o /dev/null -w '%{http_code}' "$@"
}

start_server
curl --fail --silent "$base/healthz" >/dev/null
curl --fail --silent "$base/" > "$smoke_dir/index.html"
python3 - "$smoke_dir/index.html" > "$smoke_dir/asset" <<'PY'
import re,sys
text=open(sys.argv[1]).read()
asset=re.search(r'src="(/build/assets/[^"]+\.js)"',text)
assert asset, 'built frontend asset missing'
print(asset.group(1))
PY
curl --fail --silent "$base$(cat "$smoke_dir/asset")" >/dev/null
# In production only the app's own hosts are answered.
[[ $(status -H 'Host: evil.example.net' "$base/") == 400 ]]
[[ $(status -H 'Host: bookmarks.example.com' "$base/") == 200 ]]
# Another host the app is reached at is answered, but MCP is not open on it.
[[ $(status -H 'Host: public.example.net' "$base/") == 200 ]]
[[ $(status -H 'Host: public.example.net' -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"ping"}' "$base/mcp") == 403 ]]

# Create an API token the way the web UI does: the page it redirects to shows it once.
curl --fail --silent --location --cookie-jar "$smoke_dir/cookies" --cookie "$smoke_dir/cookies" \
  -H 'Sec-Fetch-Site: same-origin' -d 'name=smoke' "$base/tokens" > "$smoke_dir/token.html"
api_token=$(python3 -c 'import re,sys;print(re.search(r"bk_[A-Za-z0-9]{43}",open(sys.argv[1]).read()).group(0))' "$smoke_dir/token.html")
[[ $(status -H 'Authorization: Bearer bk_wrong' "$base/api/bookmarks") == 401 ]]
[[ $(status "$base/api/bookmarks") == 401 ]]

request -H 'Content-Type: application/json' \
  -d '{"url":"https://example.org/smoke","title":"Smoke","tags":["smoke"]}' \
  "$base/api/bookmarks?capture=none" > "$smoke_dir/bookmark.json"
bookmark_id=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["id"])' "$smoke_dir/bookmark.json")
printf '<!doctype html><html><body><article><h1>Smoke archive</h1><p>%s</p></article></body></html>\n' \
  "$(printf 'The quick brown zebra jumps over the lazy dog. %.0s' {1..40})" > "$smoke_dir/archive.html"
request -F source=extension -F "file=@$smoke_dir/archive.html;type=text/html" \
  "$base/api/bookmarks/$bookmark_id/archives" > "$smoke_dir/archive.json"
archive_id=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["id"])' "$smoke_dir/archive.json")

# The queue worker runs next to the server: it turns the archive into reader text.
for _ in {1..100}; do
  reader_status=$(request "$base/api/bookmarks/$bookmark_id" | python3 -c 'import json,sys;print(json.load(sys.stdin)["reader_status"])')
  if [[ $reader_status == ok ]]; then break; fi
  sleep .2
done
[[ $reader_status == ok ]] || { docker logs "$server_name"; exit 1; }
[[ $(request "$base/api/bookmarks?q=zebra" | python3 -c 'import json,sys;print(json.load(sys.stdin)["count"])') == 1 ]]

# MCP answers on localhost without a token.
curl --fail --silent -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_bookmarks","arguments":{"query":"zebra"}}}' \
  "$base/mcp" | python3 -c 'import json,sys;assert json.load(sys.stdin)["result"]["structuredContent"]["total"]==1'

verify_data() {
  request "$base/api/bookmarks/$bookmark_id" > "$smoke_dir/got-bookmark.json"
  request "$base/api/bookmarks/$bookmark_id/archives" > "$smoke_dir/got-archives.json"
  python3 - "$smoke_dir/got-bookmark.json" "$smoke_dir/got-archives.json" "$archive_id" <<'PY'
import json,sys
b=json.load(open(sys.argv[1]));a=json.load(open(sys.argv[2]))
assert b['url']=='https://example.org/smoke' and b['title']=='Smoke', b
assert [x['id'] for x in a]==[int(sys.argv[3])], a
assert a[0]['source']=='extension' and a[0]['content_type']=='text/html', a
PY
  curl --fail --silent "$base/archives/$archive_id" | grep -q 'Smoke archive'
}
verify_data

# Stopping is graceful: the server and the worker finish and the container exits cleanly.
docker stop --time 30 "$server_name" >/dev/null
[[ $(docker inspect "$server_name" --format '{{.State.ExitCode}}') == 0 ]]
docker rm "$server_name" >/dev/null

start_server
verify_data
printf 'Container verified: UI, API tokens, API, queue worker, MCP, nonroot storage, graceful stop and restart persistence.\n'
