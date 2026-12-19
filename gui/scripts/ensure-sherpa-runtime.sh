#!/usr/bin/env bash
# Fetch and cache the pinned arm64 sherpa-onnx C runtime (without TTS) for
# X-ASR offline speech recognition, verifying its SHA-256 digest before use.
set -euo pipefail

gui_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
version="2.0.4"
archive_name="sherpa-onnx-v${version}-osx-arm64-shared-no-tts-lib.tar.bz2"
expected_sha256="2862e2cbd00c5a94e1a939b48f56b9d15f3a7361535e63deb92937d1928539b5"

cache_root="${gui_root}/build/cache/sherpa-onnx-v${version}-osx-arm64"
archive_path="${cache_root}/${archive_name}"
lib_dir="${cache_root}/lib"
stamp_path="${cache_root}/.verified-${expected_sha256}"

if [[ -f "${stamp_path}" && -f "${lib_dir}/libsherpa-onnx-c-api.dylib" && -f "${lib_dir}/libonnxruntime.dylib" ]]; then
  if [[ "${1:-}" == "--print-dir" ]]; then
    printf '%s\n' "${lib_dir}"
  fi
  exit 0
fi

mkdir -p "${cache_root}"

verify_sha256() {
  local file="$1"
  [[ -f "$file" ]] || return 1
  local actual
  actual="$(shasum -a 256 "$file" | awk '{print $1}')"
  [[ "$actual" == "$expected_sha256" ]]
}

if [[ -n "${GOVOICE_SHERPA_ARCHIVE:-}" && -f "${GOVOICE_SHERPA_ARCHIVE}" ]]; then
  cp -f "${GOVOICE_SHERPA_ARCHIVE}" "${archive_path}.tmp"
  if ! verify_sha256 "${archive_path}.tmp"; then
    rm -f "${archive_path}.tmp"
    echo "sherpa-onnx: SHA-256 mismatch for GOVOICE_SHERPA_ARCHIVE (${GOVOICE_SHERPA_ARCHIVE})" >&2
    exit 1
  fi
  mv -f "${archive_path}.tmp" "${archive_path}"
elif ! verify_sha256 "${archive_path}"; then
  urls=(
    "https://github.com/k2-fsa/sherpa-onnx/releases/download/v${version}/${archive_name}"
    "https://ghfast.top/https://github.com/k2-fsa/sherpa-onnx/releases/download/v${version}/${archive_name}"
  )
  downloaded=false
  for url in "${urls[@]}"; do
    rm -f "${archive_path}.tmp"
    echo "Downloading sherpa-onnx v${version} runtime (${url})..." >&2
    if curl -fL --connect-timeout 10 --speed-time 15 --speed-limit 10240 --retry 2 -o "${archive_path}.tmp" "${url}"; then
      if verify_sha256 "${archive_path}.tmp"; then
        mv -f "${archive_path}.tmp" "${archive_path}"
        downloaded=true
        break
      fi
      echo "sherpa-onnx: SHA-256 mismatch from ${url}, trying next source..." >&2
    fi
  done
  rm -f "${archive_path}.tmp"
  if [[ "${downloaded}" != true ]]; then
    echo "sherpa-onnx: failed to download verified ${archive_name}" >&2
    exit 1
  fi
fi

extract_tmp="$(mktemp -d "${cache_root}/.extract.XXXXXX")"
cleanup() { rm -rf "${extract_tmp}"; }
trap cleanup EXIT

tar -xjf "${archive_path}" -C "${extract_tmp}"
extracted_lib="${extract_tmp}/sherpa-onnx-v${version}-osx-arm64-shared-no-tts-lib/lib"

rm -rf "${lib_dir}"
mkdir -p "${lib_dir}"
for dylib in libsherpa-onnx-c-api.dylib libonnxruntime.dylib; do
  [[ -f "${extracted_lib}/${dylib}" ]] || {
    echo "sherpa-onnx: missing ${dylib} in archive" >&2
    exit 1
  }
  lipo -verify_arch arm64 "${extracted_lib}/${dylib}" || {
    echo "sherpa-onnx: ${dylib} is not arm64" >&2
    exit 1
  }
  install -m 0755 "${extracted_lib}/${dylib}" "${lib_dir}/${dylib}"
done

touch "${stamp_path}"
if [[ "${1:-}" == "--print-dir" ]]; then
  printf '%s\n' "${lib_dir}"
fi
