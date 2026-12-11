#!/bin/sh
set -eu

scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
npm test
npm run typecheck
./node_modules/.bin/openapi-typescript ../docs/openapi.json -o "$scratch/api-schema.ts"
diff -u src/api-schema.ts "$scratch/api-schema.ts"
./node_modules/.bin/vite build --outDir "$scratch/ui"
diff -r ../internal/management/ui "$scratch/ui"
