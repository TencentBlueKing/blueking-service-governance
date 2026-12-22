#!/bin/sh
# TencentBlueKing is pleased to support the open source community by making
# 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
# Copyright (C) Tencent. All rights reserved.
# Licensed under the MIT License (the "License"); you may not use this file except
# in compliance with the License. You may obtain a copy of the License at
#
#  http://opensource.org/licenses/MIT
#
# Unless required by applicable law or agreed to in writing, software distributed under
# the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
# either express or implied. See the License for the specific language governing permissions and
# limitations under the License.
#
# We undertake not to change the open source license (MIT license) applicable
# to the current version of the project delivered to anyone in the future.

# 下载并校验指定历史版本的 bkms-cli GitHub Release 产物（仅 linux/amd64）。
#
# 用法：test/e2e-compat/download-cli.sh <version> [output-dir]
#   version      如 1.0.1（不带 v 前缀，可带 v）
#   output-dir   解压目录，默认 build/releases/<version>
#
# 环境变量：
#   GITHUB_REPO   默认 TencentBlueKing/blueking-service-governance
#   OUTPUT_BIN    若设置，则将解压后的二进制复制到该路径（兼容 Makefile BKMS_CLI_BIN 用法）
#
# 产物命名与 .goreleaser.yaml 保持一致：
#   bkms-cli_{version}_linux_amd64.tar.gz，同 release 提供 checksums.txt
set -eu

REPO="${GITHUB_REPO:-TencentBlueKing/blueking-service-governance}"
VERSION="${1:?usage: download-cli.sh <version> [output-dir]}"
VERSION="${VERSION#v}"
PREFIX="bkms-cli/v${VERSION}"
OUT_DIR="${2:-build/releases/${VERSION}}"
ASSET="bkms-cli_${VERSION}_linux_amd64.tar.gz"
BASE_URL="https://github.com/${REPO}/releases/download/$(printf '%s' "${PREFIX}" | sed 's|/|%2F|g')"

mkdir -p "${OUT_DIR}"

echo "[download-cli] downloading ${VERSION} from ${BASE_URL}/${ASSET}"
if ! command -v curl >/dev/null 2>&1; then
    echo "[download-cli] curl is required" >&2
    exit 1
fi
curl -fsSL --retry 3 --retry-delay 2 -o "${OUT_DIR}/${ASSET}" "${BASE_URL}/${ASSET}"
curl -fsSL --retry 3 --retry-delay 2 -o "${OUT_DIR}/checksums.txt" "${BASE_URL}/checksums.txt"

echo "[download-cli] verifying sha256"
(
    cd "${OUT_DIR}"
    expected="$(awk -v f="${ASSET}" '$2 == f || $2 == "*" f { print $1 }' checksums.txt | head -n 1)"
    if [ -z "${expected}" ]; then
        echo "[download-cli] ${ASSET} not found in checksums.txt" >&2
        exit 1
    fi
    actual="$(sha256sum "${ASSET}" | awk '{ print $1 }')"
    if [ "${expected}" != "${actual}" ]; then
        echo "[download-cli] checksum mismatch for ${ASSET}: expected ${expected}, got ${actual}" >&2
        exit 1
    fi
)

# 在独立空目录解压，避免归档内其他文件散落到目录中
rm -rf "${OUT_DIR}/extract"
mkdir -p "${OUT_DIR}/extract"
tar -xzf "${OUT_DIR}/${ASSET}" -C "${OUT_DIR}/extract"
BIN_SRC="${OUT_DIR}/extract/bkms-cli"
if [ ! -f "${BIN_SRC}" ]; then
    BIN_SRC="$(find "${OUT_DIR}/extract" -maxdepth 2 -type f -name 'bkms-cli' | head -n 1)"
fi
if [ -z "${BIN_SRC}" ] || [ ! -f "${BIN_SRC}" ]; then
    echo "[download-cli] bkms-cli binary not found in ${ASSET}" >&2
    exit 1
fi
chmod +x "${BIN_SRC}"

# 校验版本输出与请求版本一致
ACTUAL_VERSION="$("${BIN_SRC}" version 2>/dev/null | awk -F': *' '/^Version:/ { print $2; exit }')"
if [ "${ACTUAL_VERSION}" != "${VERSION}" ]; then
    echo "[download-cli] version mismatch: expected ${VERSION}, got ${ACTUAL_VERSION}" >&2
    exit 1
fi

BIN_DST="${OUT_DIR}/bkms-cli"
cp "${BIN_SRC}" "${BIN_DST}"
chmod +x "${BIN_DST}"

if [ -n "${OUTPUT_BIN:-}" ]; then
    mkdir -p "$(dirname "${OUTPUT_BIN}")"
    cp "${BIN_DST}" "${OUTPUT_BIN}"
    chmod +x "${OUTPUT_BIN}"
fi

echo "[download-cli] bkms-cli v${VERSION} ready at ${BIN_DST}"
