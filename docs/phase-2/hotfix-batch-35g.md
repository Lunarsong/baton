# Hotfix batch 35g: a server deployed on AWS serves the CLI builds

Product-wide: every operator who deploys with `deploy/aws` gets it, and every server gets the limit on `/cli/` downloads. An agent given only the server's address reads `/agents`, downloads the CLI from `/cli/` and enrols.

## Premise (at 61c559e3)

- A release-only deploy cannot change how the server starts. `deploy/aws/deploy.sh:63-65` leaves the stack alone with `--release-only`, which `.github/workflows/deploy-aws.yml:76` runs; `deploy.sh:84-89` uploads the binary, `SHA256SUMS` and `VERSION`, and its SSM command (`deploy.sh:104`) only waits for first boot and runs the host's `/usr/local/sbin/baton-update`. That script (`deploy/aws/baton.yaml:346-386`), `/etc/baton/env` (`baton.yaml:266-274`) and `baton.service` (`baton.yaml:289-290`: `EnvironmentFile=/etc/baton/env`, an `ExecStart` without `--cli-dir`) are written once, by the stack's user data at creation.
- So the way in is the env file: `baton serve` reads `BATON_CLI_DIR` when `--cli-dir` is not given (`internal/config/config.go:340-341`). A binary from before batch 35c has no such variable (`b0ffe8f2`'s `config.go` has no `BATON_CLI_DIR`) and nothing in the code reads the environment wholesale, so it ignores the line.
- Correction to the brief: a newer binary starts when the directory is empty, but not when it is missing. `config.go:343-346` refuses the start when `BATON_CLI_DIR` names anything that is not a directory. So the env line is written only once the directory is there, and a new stack makes it, empty, before its env file names it.
- `baton-update` exits without a restart when the release is the one already running (`baton.yaml:363-366`), so an env line added by such a deploy needs a restart of its own.
- No IAM change is needed: the instance reads `releases/*` (`baton.yaml:146`) and the deploy role writes `releases/*` (`github-deploy.yaml:51-52`).
- `/cli/` is anonymous and an AWS server has no CDN in front. The product's per-address throttles key on `clientAddrOnly` (`internal/httpapi/credential.go:249`) through `auth.ThrottleKey` (`internal/auth/address.go:58`, IPv6 by its /64). The product answers a rate limit with `429 rate_limited` and `Retry-After` (`internal/problem/codes.go:218`, `writeHTTPProblem` in `internal/httpapi/layers.go`); `busy` is 503 (`codes.go:221`), so the limit answers `rate_limited`, not "429 busy".

## The change

- `deploy/aws/build.sh` cross-builds the README's six targets (`CGO_ENABLED=0`, `-trimpath`, the same clean clone, the UI embedded) into `dist/cli/` with their own `SHA256SUMS`, written inside `dist/cli/` so each line names a plain file. The server binary is the linux/arm64 build. The deploy bundle carries `dist/cli/`.
- `deploy/aws/deploy.sh` checks `dist/cli/` against its sums, then uploads the builds and their `SHA256SUMS` last under `releases/<version>/cli/` and `releases/latest/cli/`, before the server binary. It uploads `baton-cli-update`, taken from `baton.yaml` so the two never differ, under `releases/<version>/`. Its SSM command (one `sh` script, as SSM Agent runs it) starts with `set -e`, reads `/etc/baton/env` for the bucket and the region, fetches that `baton-cli-update` and installs it only if it matches the SHA-256 the command carries, then runs `baton-cli-update VERSION && baton-update VERSION && baton-cli-update --pick-up`.
- `baton-cli-update VERSION` (in `baton.yaml`'s user data, with no `${`, which `!Sub` would read): fetches `cli/SHA256SUMS` into a new directory under `/var/lib/baton-cli.d/`. When it matches the builds served, which still check, it fetches nothing more. Otherwise it fetches each name the sums list (a plain name, never `SHA256SUMS`), checks them all with `sha256sum --strict -c`, sets 755/644, points the link `/var/lib/baton-cli` at the new directory with one rename (`mv -T`), and only then makes `/etc/baton/env` hold exactly one `BATON_CLI_DIR=/var/lib/baton-cli` line (rewritten to a temporary file and renamed), and removes the builds it replaced. Any failure before the swap removes the new directory and leaves the link and the env file as they were. A lock serialises runs. `--pick-up` restarts baton and waits for `/readyz` when the running server's environment lacks the line.
- New stacks (`baton.yaml`): first boot makes `/var/lib/baton-cli.d/none` and the link to it before the env file, which has the line; it writes `baton-cli-update`; `baton-update` installs a release's builds first, and a release without `cli/` (one to go back to) keeps the builds installed. An old stack and a new one end up alike after a deploy.
- `baton serve --cli-download-rate N` (default 30, 1 to 1,000,000): each client address may download N builds an hour, refilled evenly, an IPv6 address counted by its /64. Only a GET of a listed build counts; the list, `SHA256SUMS` and HEAD do not. Past it a build answers `429 rate_limited` with `Retry-After` and sends nothing. The allowances live in memory (`ratelimit.PerKey`), at most 10,000 addresses: a full set drops the refilled ones, then any one. Guard `cli_download_rate`.
- `deploy/aws/dry-run.sh` runs the host side in a local container with a stand-in AWS CLI. The README and `deploy/aws/README.md` describe the builds, the deploy's steps and the limit.

## Commits

- `133d47a8` deploy/aws: ship the six CLI builds with each release and install them for /cli/
- `e2e37a4e` serve: --cli-download-rate limits each client address's /cli/ build downloads
- `109b7c78` docs: a deploy on AWS refreshes the CLI builds /cli/ serves; the download limit
- this record

## Checks

- Go: `go vet` on `./internal/httpapi`, `./internal/config`, `./internal/ratelimit`, `./internal/cli`, clean. `./internal/ratelimit` and `./internal/config` whole, pass (`TestPerKeyBounded`, `TestCLIDownloadRate` among them); `./internal/cli` whole, pass. `./internal/httpapi` with every guard on, both engines (`scripts/with-postgres.sh scripts/guard-check.sh ./internal/httpapi`): 83 passed, no PostgreSQL subtest skipped; 45 cases, every case as expected, `cli_download_rate` failing `TestCLIDownloadRate` (`got 200 linux build, want 429 rate_limited`).
- Red run: `TestCLIDownloadRate` on 61c559e3's code fails at the 31st download, `agents_test.go:142: got 200 linux build, want 429 rate_limited`.

- Dry run (`deploy/aws/dry-run.sh`, `fedora:44`, no network, a stand-in for `aws`, `systemctl`, `curl`, `runuser`): 40 checks, all ok. A host made before `baton-cli-update`: first deploy (builds checked, root's, 755/644; one env line; the server restarted with it; the host's script equals `baton.yaml`'s); the same release again (only `SHA256SUMS` fetched, no restart); a wrong env line twice with the server running on it (one right line, `--pick-up` restarted it); a build changed in the bucket (deploy fails naming it, link, builds and env file unchanged, `baton-update` not run, nothing left over); a `dist/cli/` that fails its sums (refused before any upload). A host made with it: first install of `latest`, and going back to a release without `cli/`.
- Red runs of the dry run: with 61c559e3's `deploy.sh` and `baton.yaml`, 4 checks fail and the run stops (no builds, no line); with the sum check removed from `baton-cli-update`, 6 fail.
- `build.sh` with stand-ins for `go` and `npm`: `dist/cli/` holds the six builds and a `SHA256SUMS` of plain names, each build made with its own `GOOS`/`GOARCH` and `CGO_ENABLED=0`, the server is the linux/arm64 build, the bundle holds `dist/cli/` (8 entries). The Docker path was not run.
- shellcheck is not installed; `bash -n` on `build.sh`, `deploy.sh`, `dry-run.sh` is clean, and the dry run executes the host scripts as shipped.

## Review (batch 35g)

- The SSM command carried `baton-cli-update` as about 3,900 characters of base64. AWS documents no length for `SendCommand`'s `Parameters` (the API reference gives none; the Systems Manager quotas list only a document's 64 KB), so the size could not be confirmed safe. `deploy.sh` now uploads the script under `releases/<version>/` and the command fetches it and checks it against the SHA-256 it carries; each step is a line of its own under `set -e`, where the base64 line's `&&` chain let a failed write fall through to an older script.
- SSM Agent joins `commands` with newlines into one `_script.sh` and runs `sh -c` on it (amazon-ssm-agent's `pluginutil.CreateScriptFile` and `runshellscript.go`), so `set -e` covers every line and the last line's `&&` chain gives the command its status. The dry run now runs the commands that way, with `sh` and none of `deploy.sh`'s environment; its stand-in `aws` refuses an `s3 cp` on the host without a region.
- Dry run: 49 checks, all ok, a `baton-cli-update` changed in the bucket among them (the deploy fails saying so; the host's script, builds, env file and server stay as they were). Red with the sum check removed (9 fail) and with the region export removed.
- `TestCLIDownloadRate` also covers a server behind a proxy that sets `CF-Connecting-IP`: each client it names has its own allowance, and a forged `X-Forwarded-For` changes none. Red when the limit ignores `--trusted-proxy-header` (`agents_test.go:167`).

## Notes

- Each release adds its builds (six of tens of megabytes) under `releases/<version>/cli/` in the bucket, whose lifecycle rule expires only old object versions.
- On AWS the limit is the default 30; changing it means adding `--cli-download-rate` to `baton.service`'s `ExecStart` on the host, since the env file carries no such setting.

## Install

Installed with hotfix-batches 35b and 35c as e403c036; the checks are in hotfix-batch-35c.md's "Check and install".
