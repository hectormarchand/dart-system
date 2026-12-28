#!/usr/bin/env bash

set -euo pipefail

DOCKER_CONTEXT=rasp
RASP_SSH=${RASP_SSH:-hector@192.168.1.24}
RULES=docker/rasp/99-dart-cameras.rules

# Docker resolves the /dev/video-dart-* devices on the host: install the udev rule creating them (sudo asked only on change).
if ! ssh "$RASP_SSH" "cat /etc/udev/rules.d/99-dart-cameras.rules 2>/dev/null" | cmp -s - "$RULES"; then
  scp "$RULES" "$RASP_SSH:/tmp/99-dart-cameras.rules"
  ssh -t "$RASP_SSH" 'sudo install -m 644 /tmp/99-dart-cameras.rules /etc/udev/rules.d/ \
    && sudo udevadm control --reload && sudo udevadm trigger --subsystem-match=video4linux --action=add'
fi

if docker context inspect ${DOCKER_CONTEXT} >/dev/null 2>&1; then
  docker context update ${DOCKER_CONTEXT} --docker "host=ssh://${RASP_SSH}"
else
  docker context create ${DOCKER_CONTEXT} --docker "host=ssh://${RASP_SSH}"
fi

docker --context ${DOCKER_CONTEXT} compose -f docker/rasp/docker-compose.yml up -d --build --remove-orphans
