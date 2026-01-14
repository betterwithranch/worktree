#!/bin/bash
# worktree-cli installer script
# Usage: curl -sSL https://raw.githubusercontent.com/craigisrael/worktree-cli/main/install.sh | bash

set -e

REPO="craigisrael/worktree-cli"
INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"
BINARY_NAME="worktree"

# Detect OS and architecture
detect_platform() {
    local os arch

    os="$(uname -s | tr '[:upper:]' '[:lower:]')"
    arch="$(uname -m)"

    case "$os" in
        linux) os="linux" ;;
        darwin) os="darwin" ;;
        mingw*|msys*|cygwin*) os="windows" ;;
        *)
            echo "Unsupported OS: $os"
            exit 1
            ;;
    esac

    case "$arch" in
        x86_64|amd64) arch="x86_64" ;;
        arm64|aarch64) arch="arm64" ;;
        *)
            echo "Unsupported architecture: $arch"
            exit 1
            ;;
    esac

    echo "${os}_${arch}"
}

# Get the latest release version
get_latest_version() {
    curl -sSL "https://api.github.com/repos/${REPO}/releases/latest" | \
        grep '"tag_name":' | \
        sed -E 's/.*"([^"]+)".*/\1/'
}

# Download and install
install() {
    local platform version url tmp_dir

    platform="$(detect_platform)"
    version="${VERSION:-$(get_latest_version)}"

    if [ -z "$version" ]; then
        echo "Error: Could not determine latest version"
        exit 1
    fi

    echo "Installing worktree-cli ${version} for ${platform}..."

    # Construct download URL
    local ext="tar.gz"
    if [[ "$platform" == windows* ]]; then
        ext="zip"
    fi

    url="https://github.com/${REPO}/releases/download/${version}/worktree-cli_${version#v}_${platform}.${ext}"

    # Create temp directory
    tmp_dir="$(mktemp -d)"
    trap "rm -rf '$tmp_dir'" EXIT

    # Download
    echo "Downloading from ${url}..."
    if ! curl -sSL "$url" -o "${tmp_dir}/worktree.${ext}"; then
        echo "Error: Failed to download from ${url}"
        exit 1
    fi

    # Extract
    cd "$tmp_dir"
    if [ "$ext" = "zip" ]; then
        unzip -q "worktree.zip"
    else
        tar -xzf "worktree.tar.gz"
    fi

    # Install
    if [ ! -f "$BINARY_NAME" ]; then
        echo "Error: Binary not found in archive"
        exit 1
    fi

    chmod +x "$BINARY_NAME"

    # Move to install directory
    if [ -w "$INSTALL_DIR" ]; then
        mv "$BINARY_NAME" "${INSTALL_DIR}/${BINARY_NAME}"
    else
        echo "Installing to ${INSTALL_DIR} (requires sudo)..."
        sudo mv "$BINARY_NAME" "${INSTALL_DIR}/${BINARY_NAME}"
    fi

    echo ""
    echo "worktree-cli ${version} installed successfully to ${INSTALL_DIR}/${BINARY_NAME}"
    echo ""
    echo "Run 'worktree --help' to get started"
}

# Main
main() {
    # Check for required commands
    for cmd in curl tar; do
        if ! command -v "$cmd" &> /dev/null; then
            echo "Error: Required command '$cmd' not found"
            exit 1
        fi
    done

    install
}

main "$@"
