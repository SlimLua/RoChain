#!/bin/bash
set -euo pipefail
cd /mnt/cache/.rochain
cmd=$1
args=(--network rochain-db --read-only --cap-drop ALL --user 65532:65532 --security-opt no-new-privileges --pids-limit 100 --memory 768m --log-opt max-size=10m --log-opt max-file=3 --entrypoint /hosted -v "$PWD/bin/hosted:/hosted:ro")
case $cmd in
 api) role=rc_api; args+=(--network rochain-edge) ;;
 admin) role=rc_reader; args+=(--env-file "$PWD/secrets/access.env" --network rochain-edge) ;;
 work|step) role=rc_worker ;;
 check) role=rc_reader ;;
 *) exit 2 ;;
esac
case $cmd in
 api|admin) args+=(--health-cmd '/hosted probe' --health-interval 15s --health-retries 4 --health-timeout 5s) ;;
esac
case $cmd in
 check|step) args+=(--rm) ;;
 *) args+=(-d --restart always --name "rochain-$cmd") ;;
esac
exec docker run "${args[@]}" -v "$PWD/secrets/$role:/run/dbpw:ro" postgres@sha256:84962f84a57fd2e6333de040999ad81cb6497e10bbf428579955fec06c5db325 "$cmd"
