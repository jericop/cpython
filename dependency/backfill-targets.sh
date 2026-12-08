#!/usr/bin/env bash

# Builds a target (e.g. resolute) for the Python versions that buildpack.toml
# already has, and adds the new entries to buildpack.toml.
#
# update-dependencies-from-metadata.yml only builds versions newer than the ones
# in buildpack.toml, so a newly added target is missing from existing versions.
# This does the same retrieve, compile, test and update steps for them.
#
# Nothing is uploaded. The URI of each entry is where the tarball has to be
# uploaded to (https://artifacts.paketo.io/python/<file>); the aws commands to
# do that are printed at the end.

set -euo pipefail
shopt -s inherit_errexit 2> /dev/null || true # not available in bash 3.2 (macOS)

usage() {
  cat <<'EOF'
Usage: dependency/backfill-targets.sh [--targets all] [--version 3.14.10] [--skip-test]

  --targets    "all" (every missing target) or comma separated targets (default: all)
  --version    only add the targets to this version (default: every version)
  --skip-test  do not run dependency/test against the compiled tarballs

Requires docker, go, jq and jam. buildpack.toml is updated in place.
EOF
}

targets="all"
only_version=""
skip_test="false"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --targets) targets="${2:?--targets needs a value}"; shift 2 ;;
    --version) only_version="${2:?--version needs a value}"; shift 2 ;;
    --skip-test) skip_test="true"; shift ;;
    -h | --help) usage; exit 0 ;;
    *) echo "unknown argument: $1" >&2; usage >&2; exit 1 ;;
  esac
done

for tool in docker go jq jam; do
  command -v "${tool}" > /dev/null || { echo "${tool} is required" >&2; exit 1; }
done

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
workdir="$(mktemp -d)"
metadata="${workdir}/metadata.json"
finished="${workdir}/finished.json"

echo "Working in ${workdir}"

echo "Retrieving the missing '${targets}' entries"
(
  cd "${repo_root}/dependency/retrieval"
  BACKFILL_TARGETS="${targets}" go run . \
    --buildpack_toml_path "${repo_root}/buildpack.toml" \
    --output "${metadata}"
)

if [[ -n "${only_version}" ]]; then
  jq --arg version "${only_version}" 'map(select(.version == $version))' "${metadata}" > "${metadata}.filtered"
  mv "${metadata}.filtered" "${metadata}"
fi

if [[ "$(jq 'length' "${metadata}")" == "0" ]]; then
  echo "buildpack.toml already has '${targets}' for every version, nothing to do"
  exit 0
fi

echo '[]' > "${finished}"
uploads=()

while read -r entry; do
  version="$(jq -r '.version' <<< "${entry}")"
  target="$(jq -r '.target' <<< "${entry}")"
  os="$(jq -r '.os' <<< "${entry}")"
  arch="$(jq -r '.arch' <<< "${entry}")"
  platform="${os}/${arch}"
  image="cpython-compile-${target}-${arch}"
  outdir="${workdir}/${version}-${target}-${os}-${arch}"
  mkdir -p "${outdir}"

  echo "Compiling python ${version} for ${target} ${platform}"
  docker build --platform "${platform}" --tag "${image}" \
    --file "${repo_root}/dependency/actions/compile/${target}.Dockerfile" \
    "${repo_root}/dependency/actions/compile"
  docker run --rm --platform "${platform}" --volume "${outdir}:/home" "${image}" \
    --outputDir /home --target "${target}" --version "${version}" --os "${os}" --arch "${arch}"

  tarball="$(basename "${outdir}"/*.tgz)"
  checksum="$(cat "${outdir}/${tarball}.checksum")"
  uri="https://artifacts.paketo.io/python/${tarball}"

  if [[ "${skip_test}" != "true" ]]; then
    echo "Testing ${tarball}"
    make -C "${repo_root}/dependency" test \
      version="${version}" tarballPath="${outdir}/${tarball}" os="${os}" arch="${arch}"
  fi

  jq --argjson entry "${entry}" --arg checksum "${checksum}" --arg uri "${uri}" \
    '. + [$entry | .checksum = $checksum | .uri = $uri]' "${finished}" > "${finished}.next"
  mv "${finished}.next" "${finished}"
  uploads+=("aws s3 cp ${outdir}/${tarball} s3://paketo-buildpacks/python/${tarball}")
done < <(jq -c '.[]' "${metadata}")

echo "Updating buildpack.toml"
jam update-dependencies --buildpack-file "${repo_root}/buildpack.toml" --metadata-file "${finished}"

git -C "${repo_root}" diff --stat -- buildpack.toml

echo
echo "buildpack.toml is updated. The tarballs are not uploaded yet. Upload them"
echo "(this needs access to the paketo-buildpacks bucket) before merging:"
printf '  %s\n' "${uploads[@]}"
echo "Everything generated is in ${workdir}"
