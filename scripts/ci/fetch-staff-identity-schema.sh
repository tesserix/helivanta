#!/usr/bin/env bash
set -euo pipefail
[[ $# == 1 ]]
curl --fail --silent --show-error --location \
  https://raw.githubusercontent.com/tesserix/tesserix-k8s/a84908169bfd2479088f9919ca275a0a9a84c00c/charts/apps/db-schema-bootstrap/schemas/global/global/onboarding_db.sql \
  --output "$1"
printf '%s  %s\n' cea0d9d6d6d2394560ea39f78db00f2523abe2bb9c04065cf8ee3b9247958a2a "$1" | shasum -a 256 -c
