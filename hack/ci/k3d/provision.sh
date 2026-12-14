#!/usr/bin/env bash

# Description: This script provisions a k3d cluster.
# Requires k3d to be installed (run install-k3d.sh once beforehand).
# Environment variables:
# - K3D_CONFIGURATION - configuration preset, used to load configurations/${K3D_CONFIGURATION}/vars.sh

set -eo pipefail
script_dir="$(dirname "$(readlink -f "$0")")"
# shellcheck source=../common.sh
source "${script_dir}/../common.sh"

echo "Started provision script"

require_vars K3D_CONFIGURATION
load_configuration "${K3D_CONFIGURATION}"
setup_local_bin

K3S_IMAGE="rancher/k3s:v${KUBERNETES_VERSION}-k3s1"

# apply_verified_manifest <url> <expected_sha256> [kubectl_verb]
# Downloads a manifest, verifies its SHA256 against the pinned checksum, and only
# then applies it to the cluster. Fails closed on checksum mismatch.
apply_verified_manifest() {
    local url="$1"
    local expected_checksum="$2"
    local verb="${3:-apply}"
    local tmp_file
    tmp_file="$(mktemp)"
    # shellcheck disable=SC2064
    trap "rm -f '${tmp_file}'" RETURN

    echo "Downloading manifest ${url}..."
    curl -fsSL "${url}" -o "${tmp_file}"

    echo "Verifying checksum..."
    # shasum is available on both macOS and Linux; -a 256 selects SHA-256
    echo "${expected_checksum}  ${tmp_file}" | shasum -a 256 --check --quiet

    kubectl "${verb}" -f "${tmp_file}"
}

echo "Configuration:"
echo "  Kubernetes version: ${KUBERNETES_VERSION}"
echo "  k3d version: ${K3D_VERSION}"
echo "  k3s image: ${K3S_IMAGE}"
echo "  Agents: ${AGENTS}"
echo "  Servers: ${SERVERS}"
echo "  Servers memory: ${SERVERS_MEMORY}g"
echo "  Use Calico: ${USE_CALICO}"
echo "  Calico version: ${CALICO_VERSION}"
echo "  Use KWOK: ${USE_KWOK}"
echo "  KWOK version: ${KWOK_VERSION}"
echo "  Kwok nodes: ${KWOK_NODES}"

# Function to provision cluster with Calico
provision_calico_cluster() {
    if [ "${AGENTS}" -gt 0 ]; then
        echo "Error: script does not support calico setup with AGENTS > 0. Please use AGENTS=0."
        exit 1
    fi

    echo "Provisioning k3d cluster with Calico CNI..."

    # 443 is bound to 127.0.0.1 to avoid the runner's outbound-proxy on
    # 127.0.0.2:443 (see provision_regular_cluster for the full explanation).
    k3d cluster create \
        --agents "${AGENTS}" \
        --servers "${SERVERS}" \
        --servers-memory "${SERVERS_MEMORY}g" \
        --port 80:80@loadbalancer \
        --port 127.0.0.1:443:443@loadbalancer \
        --k3s-arg "--flannel-backend=none@all" \
        --k3s-arg "--disable=traefik@server:*" \
        --k3s-arg '--tls-san=host.docker.internal@server:*' \
        --image "${K3S_IMAGE}"

    echo "Installing Calico ${CALICO_VERSION}..."
    local calico_base="https://raw.githubusercontent.com/projectcalico/calico/${CALICO_VERSION}/manifests"
    apply_verified_manifest "${calico_base}/operator-crds.yaml"    "${CALICO_CHECKSUM_OPERATOR_CRDS}"    create
    apply_verified_manifest "${calico_base}/tigera-operator.yaml"  "${CALICO_CHECKSUM_TIGERA_OPERATOR}"  create
    apply_verified_manifest "${calico_base}/custom-resources.yaml" "${CALICO_CHECKSUM_CUSTOM_RESOURCES}" create

    kubectl rollout status -n kube-system deployment coredns
    kubectl patch installation default --type=merge -p '{"spec":{"cni":{"binDir":"/var/lib/rancher/k3s/data/cni", "confDir":"/var/lib/rancher/k3s/agent/etc/cni/net.d"}}}'

}

# Function to provision regular cluster (without traefik)
provision_regular_cluster() {
    echo "Provisioning k3d cluster (regular, without traefik)..."

    # Bind 443 to 127.0.0.1, not all interfaces: GitHub runners already have an
    # outbound-proxy on 127.0.0.2:443, which a 0.0.0.0:443 bind overlaps,
    # failing with "bind host port 0.0.0.0:443/tcp: address already in use".
    # 127.0.0.1 is a distinct loopback address that does not overlap 127.0.0.2.
    k3d cluster create \
        --agents "${AGENTS}" \
        --servers-memory "${SERVERS_MEMORY}g" \
        --port 80:80@loadbalancer \
        --port 127.0.0.1:443:443@loadbalancer \
        --k3s-arg '--disable=traefik@server:*' \
        --image "${K3S_IMAGE}"
}

setup_kwok() {
    echo "Installing KWOK"
    # KWOK repository
    KWOK_REPO=kubernetes-sigs/kwok
    local kwok_base="https://github.com/${KWOK_REPO}/releases/download/${KWOK_VERSION}"
    apply_verified_manifest "${kwok_base}/kwok.yaml"       "${KWOK_CHECKSUM_KWOK}"
    apply_verified_manifest "${kwok_base}/stage-fast.yaml" "${KWOK_CHECKSUM_STAGE_FAST}"
    kubectl apply -f "hack/manifests/chaos/job-pod-running.yaml"

    if [[ "${KWOK_NODES}" -gt 0 ]]; then
        echo "Creating ${KWOK_NODES} fake Nodes..."
        for i in $(seq 1 "${KWOK_NODES}"); do
            (
                export KWOK_NODE_NAME="kwok-node-${i}"
                check_envsubst_vars "${script_dir}/kwok-node-template.yaml"
                envsubst < "${script_dir}/kwok-node-template.yaml" | kubectl apply -f -
            )
        done
    fi
}

echo "Provision cluster"
if [ "${USE_CALICO}" = true ]; then
    provision_calico_cluster
else
    provision_regular_cluster
fi

if [ "${USE_KWOK}" = true ]; then
    echo "Setup KWOK"
    setup_kwok
fi

echo "Provision script finished"
