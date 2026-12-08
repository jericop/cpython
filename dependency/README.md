# Dependency

Pre-compiled distributions of Python are provided for the Paketo stacks (i.e.
`io.buildpacks.stack.resolute`, `io.buildpacks.stack.jammy`, and
`io.buildpacks.stacks.noble`).

Source distributions of Python are provided for all other linux stacks.

This directory contains scripts and GitHub Actions to facilitate the following:
* Identifying when there is a new version of Python available
* Compiling Python against all supported stacks
* Packing the Python source for use in all other stacks (i.e. where we do not
provide pre-compiled binaries of python)

## Running locally

Running the steps locally can be useful for iterating on the compilation process
(e.g. changing compilation options) as well as debugging.

### Retrieval

Retrieve latest versions with:

```
cd ./retrieval

go run main.go \
  --buildpack-toml-path ../../buildpack.toml \
  --output /path/to/retrieved.json
```

See [retrieval/README.md](retrieval/README.md) for more details.

### Compilation

To compile on Ubuntu 22.04 (Jammy):

```
docker build \
  --tag cpython-compilation-jammy \
  --file ./actions/compile/jammy.Dockerfile \
  ./actions/compile

output_dir=$(mktemp -d)

docker run \
  --volume $output_dir:/tmp/compilation \
  cpython-compilation-jammy \
    --outputDir /tmp/compilation \
    --target jammy \
    --version 3.10.7
```

See [actions/compile/README.md](actions/compile/README.md) for more details.

## Adding a target to versions that are already shipped

The update workflow only builds versions that are newer than the ones in
`buildpack.toml`. When a new target is added (e.g. a new Ubuntu release), versions
that are already listed never get it. To add the target to them, first add it
to the Dockerfiles (`actions/compile` and `test`), `supportedStacks` in
`retrieval/main.go`, and the tests. Then:

* **GitHub:** run the `Backfill Dependency Targets` workflow with its defaults.
  It finds every target that is missing from the existing versions, compiles and
  tests the tarballs, uploads them, and opens a PR that adds them to
  `buildpack.toml`. Like the update workflow, it reuses its branch and PR if they
  already exist. A maintainer reviews and merges the PR.
  Set `dry_run` to only print the `buildpack.toml` diff in the job summary
  (and attach the file as an artifact) without uploading or opening a PR.
* **Locally:** run `./backfill-targets.sh` (see `--help`). It compiles and tests
  the tarballs with Docker and updates `buildpack.toml`.
  The tarballs still need to be uploaded; the commands are printed.

Both set `BACKFILL_TARGETS` for retrieval, which then generates metadata for the
missing targets of the existing versions instead of looking for new versions.
