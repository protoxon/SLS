#!/usr/bin/env bash
# Install the sls binary from a GitHub Release.
#   curl -fsSL https://github.com/protoxon/SLS/releases/latest/download/install-linux.sh | bash
#   SLS_VERSION=v0.3.0 bash install-linux.sh
set -euo pipefail

REPO="protoxon/SLS"
VERSION="${SLS_VERSION:-latest}"

os="linux"
case "$(uname -m)" in
  x86_64 | amd64) arch="amd64" ;;
  aarch64 | arm64) arch="arm64" ;;
  *)
    echo "unsupported architecture: $(uname -m)" >&2
    exit 1
    ;;
esac

asset="sls-${os}-${arch}"
if [[ "${VERSION}" == "latest" ]]; then
  url="https://github.com/${REPO}/releases/latest/download/${asset}"
else
  case "${VERSION}" in
    v*) ;;
    *) VERSION="v${VERSION}" ;;
  esac
  url="https://github.com/${REPO}/releases/download/${VERSION}/${asset}"
fi

if [[ -n "${SLS_INSTALL_DIR:-}" ]]; then
  bindir="${SLS_INSTALL_DIR}"
elif [[ -w /usr/local/bin ]]; then
  bindir="/usr/local/bin"
else
  bindir="${HOME}/.local/bin"
fi

mkdir -p "${bindir}"
tmp="$(mktemp)"
trap 'rm -f "${tmp}"' EXIT

echo "Downloading ${url}"
curl -fsSL "${url}" -o "${tmp}"
chmod 0755 "${tmp}"
mv "${tmp}" "${bindir}/sls"
trap - EXIT

echo "Installed sls to ${bindir}/sls"
if [[ ":${PATH}:" != *":${bindir}:"* ]]; then
  echo "Add ${bindir} to PATH to run sls."
fi
