#!/bin/sh
set -eu
umask 077
export PGUSER=rc_backup PGDATABASE=rochain PGHOST=rochain-postgres PGCONNECT_TIMEOUT=10
export PGPASSWORD="$(cat /run/dbpw)"
while :; do
  f=/backups/rochain-$(date -u +%Y%m%d-%H%M%S).dump
  pg_dump --format=custom --no-owner --file="$f.partial"
  pg_restore --file=/dev/null "$f.partial"
  mv "$f.partial" "$f"
  echo "Verified archive $f"
  find /backups -type f -name 'rochain-????????-??????.dump' -mtime +7 -delete
  sleep 21600
done
