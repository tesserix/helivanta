#!/usr/bin/env bash
set -euo pipefail
[[ $# == 1 ]]
curl --fail --silent --show-error --location \
  https://raw.githubusercontent.com/tesserix/tesserix-k8s/192cfbea7ffbe6792fb1b7d5a581ee1f9cd89f7d/charts/apps/db-schema-bootstrap/schemas/global/global/onboarding_db.sql \
  --output "$1"
printf '%s  %s\n' 8870891b521206c1ee98b1e5c4ab4682833ac6347101d8974f57d97fcd7405bc "$1" | shasum -a 256 -c
