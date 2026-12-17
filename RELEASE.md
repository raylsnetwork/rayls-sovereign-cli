# Release Process for Rayls CLI

A release has two parts, and both are needed:

1. **GitHub Release** — automatic. Pushing a `v*` tag runs
   [`.github/workflows/release.yml`](.github/workflows/release.yml), which runs
   the tests and then goreleaser. goreleaser builds the four binaries
   (`rayls-<os>-<arch>`) and a `SHA256SUMS` file and attaches them to a GitHub
   Release for the tag.
2. **cli.rayls.com** — manual. This is what users actually install from (the
   README `curl` commands) and what `rayls update check` reads
   (`https://cli.rayls.com/manifest.json`). The workflow does **not** publish
   here. Until you upload, nobody gets the new version.

`cli.rayls.com` is a CDN in front of the private S3 bucket `rayls-cli`. The
bucket is not publicly readable, so the direct S3 URLs return 403.

## Version numbering

The CLI uses semantic versioning, `vMAJOR.MINOR.PATCH`, on **its own version
line**:

- **PATCH** (`v2.1.0` → `v2.1.1`): bug fixes, no new flags or commands.
- **MINOR** (`v2.1.x` → `v2.2.0`): new flags, commands or topologies that keep
  existing invocations working.
- **MAJOR** (`v2.x` → `v3.0.0`): changes that break existing invocations.

The CLI version is **not** the Rayls stack version. `3.0.1` is the version of
the components the CLI deploys (contracts, relayer, CTS images); a CLI release
that only changes the CLI keeps deploying the same stack. Do not number a CLI
release after the stack.

The version is not stored in the source: goreleaser stamps the tag into the
binary (`-X main.Version={{ .Tag }}`). There is no file to bump.

## Before you start

- `gh`, authenticated, with permission to push tags to this repo.
- `aws`, with write access to `s3://rayls-cli`.
- The change is merged to `main` and CI is green.
- For anything that changes what `rayls init` deploys: run the affected `init`
  end to end against the published images and then `rayls verify public-chain`.
  CI only runs unit tests, so it cannot catch a deploy that fails at runtime.

## Steps

Set the version once:

```bash
VERSION=v2.1.1
```

### 1. Tag `main`

```bash
git checkout main && git pull
git tag -a "$VERSION" -m "$VERSION"
git push origin "$VERSION"
gh run watch          # the `release` workflow
```

To rehearse the workflow without affecting users, push a pre-release tag first
(`v2.1.1-rc.1`). goreleaser marks it as a pre-release, and nothing reaches
cli.rayls.com until step 4.

If the workflow fails, fix it and re-run it. Until step 4 the tag is not visible
to users, so deleting and re-pushing it is safe.

### 2. Write the release notes

goreleaser generates a changelog from the commit subjects. Edit the GitHub
Release so it leads with what changed for users, and include any workaround for
people who cannot update yet.

### 3. Back up what is live

The files on cli.rayls.com have fixed names and are overwritten in place, so
keep a copy to roll back to:

```bash
mkdir -p backup
for p in darwin-amd64 darwin-arm64 linux-amd64 linux-arm64; do
  curl -fL "https://cli.rayls.com/rayls-$p" -o "backup/rayls-$p"
done
curl -fL https://cli.rayls.com/manifest.json -o backup/manifest.json
```

### 4. Publish the release binaries to cli.rayls.com

Publish the binaries the workflow built, so both channels serve identical bytes
built from the tag in CI:

```bash
gh release download "$VERSION" -D dist --clobber
(cd dist && sha256sum -c SHA256SUMS)

for p in darwin-amd64 darwin-arm64 linux-amd64 linux-arm64; do
  sha256sum "dist/rayls-$p" | cut -d' ' -f1 > "dist/rayls-$p.sha256"
done
scripts/generate-manifest.sh "$VERSION"     # writes manifest.json
```

Upload the binaries first and the manifest last, so the update check never
advertises a version that is not there yet:

```bash
for p in darwin-amd64 darwin-arm64 linux-amd64 linux-arm64; do
  aws s3 cp "dist/rayls-$p" "s3://rayls-cli/rayls-$p"
done
aws s3 cp manifest.json s3://rayls-cli/manifest.json --content-type application/json
```

Two things to avoid:

- **Do not use `make upload-s3`.** It depends on `build-all`, so it rebuilds the
  binaries before uploading. The rebuilt files have a new build date and so
  different checksums from the ones in `manifest.json`, and without `VERSION=`
  they report `v0.0.1`.
- **Do not pass `--acl public-read`.** The bucket is private; the CDN is the
  only way in.

### 5. Verify what users get

```bash
curl -s https://cli.rayls.com/manifest.json | grep '"version"'
for p in darwin-amd64 darwin-arm64 linux-amd64 linux-arm64; do
  echo "$p $(curl -fsL "https://cli.rayls.com/rayls-$p" | sha256sum | cut -d' ' -f1)"
done
```

The version must be the new one and each checksum must equal the matching
`sha256` in `manifest.json`. If the old files are still served, invalidate
`/manifest.json` and the four `/rayls-*` paths on the CDN and check again.

Then check as a user would:

```bash
curl -fL https://cli.rayls.com/rayls-linux-amd64 -o rayls && chmod +x rayls
./rayls version             # the new version and the tag's commit
```

From a binary of the previous version, `rayls update check` must offer the new
one, and the release notes link it prints must open.

### 6. Announce

Update any docs outside this repo that the release affects, and reply wherever
the bug was reported.

## Rolling back

Re-upload the files from `backup/`, binaries first and `manifest.json` last,
then repeat step 5. Leave the Git tag and GitHub Release in place and fix
forward with a new patch version.

## Building locally

For testing only; do not publish local builds.

```bash
VERSION=v2.1.1-dev make build     # ./rayls for the current platform
make test
```

## manifest.json

Generated by `scripts/generate-manifest.sh <version>` from the `.sha256` files
in `dist/`. It is not committed.

```json
{
  "version": "v2.1.1",
  "released": "2026-12-17T15:30:00Z",
  "releaseNotes": "https://github.com/raylsnetwork/rayls-sovereign-cli/releases/tag/v2.1.1",
  "platforms": {
    "linux-amd64": {
      "url": "https://cli.rayls.com/rayls-linux-amd64",
      "sha256": "..."
    }
  }
}
```

`rayls update check` compares `version` with the running binary and prints the
`url` for the user's platform. It does not download or verify anything itself,
so a wrong `sha256` goes unnoticed by the CLI — step 5 is the check.

## Troubleshooting

**`rayls update check` reports "no binary available for platform".** The
manifest has no entry for that `<os>-<arch>`. All four platforms must be built
and listed.

**The update check still shows the old version.** Either the CDN is serving a
cached `manifest.json` (invalidate it), or the user's result is cached: the CLI
caches the last check in `~/.rayls/update-check.json` for 24 hours, and
`rayls update check` refreshes it.

**"Your version is newer than the published version".** The binary reports a
higher version than `manifest.json`. Expected for local `-dev` builds; after a
release it means the manifest was not uploaded.
