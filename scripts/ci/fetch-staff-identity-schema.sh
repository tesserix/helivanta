#!/usr/bin/env bash
set -euo pipefail
[[ $# == 1 ]]
curl --fail --silent --show-error --location \
  https://raw.githubusercontent.com/tesserix/tesserix-k8s/fa5aebf64fe352e68e5c7e1cc882630c41f46c27/charts/apps/db-schema-bootstrap/schemas/global/global/onboarding_db.sql \
  --output "$1"
printf '%s  %s\n' 6b6ca397522fc178e501a740e7f965cc2c04b4c65c7c1aa10c5f6048b554dbae "$1" | shasum -a 256 -c
