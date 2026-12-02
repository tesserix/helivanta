#!/usr/bin/env bash
set -euo pipefail
[[ $# == 1 ]]
curl --fail --silent --show-error --location \
  https://raw.githubusercontent.com/tesserix/tesserix-k8s/789734fe00c9b560d6e4c319052b66985fb6d458/charts/apps/db-schema-bootstrap/schemas/global/global/onboarding_db.sql \
  --output "$1"
printf '%s  %s\n' e997985ae65f6cf8f8c6dd79abbf6ecaa8c9c5472df910a546e634edd8e98478 "$1" | shasum -a 256 -c
