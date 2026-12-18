# Unraid staging services

Build the Linux amd64 executable with `go build -tags rochain_staging -o hosted ./backend/cmd/hosted` and place it at `bin/hosted` under the deployment directory.

The scripts assume a dedicated PostgreSQL 17 database named `rochain`, an internal Docker network named `rochain-db` and an edge network named `rochain-edge`. The database container must resolve as `rochain-postgres`. The service script currently uses `/mnt/cache/.rochain` as its deployment directory. Adjust the path for your server.

Run the hosted binary with the migration command and a postgres password file mounted at `/run/dbpw` on the database network. Apply `roles.sql` once as the database administrator and set passwords for the created login roles separately. Store their password files in `secrets/` with restricted permissions.

The admin container reads `secrets/access.env` containing `OWNER_HOST`, `OWNER_EMAIL`, `ACCESS_ISSUER` and `ACCESS_AUD`. Configure Cloudflare Access for the chosen hostname before publishing it. The dashboard verifies signed Access tokens and permits read-only staging access. Keep credentials outside Git.

The backup script requires a writable `/backups` mount and a read-only password file at `/run/dbpw`. Keep independent copies and test restores. This deployment is intended for staging and requires additional review before production use.
