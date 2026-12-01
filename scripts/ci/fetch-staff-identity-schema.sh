#!/usr/bin/env bash
set -euo pipefail
[[ $# == 1 ]]
curl --fail --silent --show-error --location \
  https://raw.githubusercontent.com/tesserix/tesserix-k8s/ce0786f9893ef1100f508ad26d30e92b4cca4e98/charts/apps/db-schema-bootstrap/schemas/global/global/onboarding_db.sql \
  --output "$1"
printf '%s  %s\n' cea0d9d6d6d2394560ea39f78db00f2523abe2bb9c04065cf8ee3b9247958a2a "$1" | shasum -a 256 -c
