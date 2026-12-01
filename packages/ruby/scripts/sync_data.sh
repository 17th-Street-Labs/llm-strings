#!/bin/sh
# Copy the shared provider data from packages/spec into this gem.
set -e
here="$(cd "$(dirname "$0")/.." && pwd)"
cp "$here/../spec/data.json" "$here/lib/llm_strings/data.json"
echo "copied packages/spec/data.json -> lib/llm_strings/data.json"
