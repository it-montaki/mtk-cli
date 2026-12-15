#!/bin/sh
# Installs the mtk binary into ~/.mtk/bin. A piped script cannot change the
# parent shell PATH; the next command in the prompt exports it.
set -eu

dest="${HOME}/.mtk/bin"
mkdir -p "${dest}" "${HOME}/.mtk/cache"

os_name=$(uname -s)
arch_name=$(uname -m)
case "${os_name}" in
  Darwin) os_name=darwin ;;
  Linux) os_name=linux ;;
  *)
    echo "unsupported operating system: ${os_name}" >&2
    exit 1
    ;;
esac
case "${arch_name}" in
  arm64 | aarch64) arch_name=arm64 ;;
  x86_64 | amd64) arch_name=amd64 ;;
  *)
    echo "unsupported architecture: ${arch_name}" >&2
    exit 1
    ;;
esac

base="https://github.com/it-montaki/mtk-cli/releases/latest/download"
asset="mtk_${os_name}_${arch_name}"
tmp="${HOME}/.mtk/cache/install"
mkdir -p "${tmp}"
curl -fsSL "${base}/SHA256SUMS" -o "${tmp}/SHA256SUMS"
curl -fsSL "${base}/${asset}" -o "${tmp}/${asset}"

if command -v sha256sum >/dev/null 2>&1; then
  (cd "${tmp}" && sha256sum -c SHA256SUMS --ignore-missing)
else
  expected=$(awk -v asset="${asset}" '$2 == asset { print $1 }' "${tmp}/SHA256SUMS")
  actual=$(shasum -a 256 "${tmp}/${asset}" | awk '{ print $1 }')
  if [ "${expected}" != "${actual}" ]; then
    echo "checksum mismatch for ${asset}" >&2
    exit 1
  fi
fi

mv "${tmp}/${asset}" "${dest}/mtk"
chmod 755 "${dest}/mtk"

line='export PATH="$HOME/.mtk/bin:$PATH"'
rc="${HOME}/.bashrc"
if [ "$(uname -s)" = "Darwin" ]; then
  rc="${HOME}/.zshrc"
fi
if [ ! -f "${rc}" ] || ! grep -q '.mtk/bin' "${rc}"; then
  printf '\n%s\n' "${line}" >> "${rc}"
fi

echo "Installed ${dest}/mtk"
echo "This shell does not see it yet. Run:"
echo "  export PATH=\"\$HOME/.mtk/bin:\$PATH\""
