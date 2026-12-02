#!/usr/bin/env bash
# Publish the sprout-tuned qwen3.5-4b (MLX 5-bit) to the SproutFoundry org.
#
# Uses HUGGING_FACE_TOKEN from sinter/.env — the org's fine-grained token —
# and prefers it over any HF_TOKEN in the environment, which is usually the
# personal read-only one. The check below looks at the token's permissions
# on the org, not its role label (fine-grained tokens report "fineGrained").
#
#   scripts/publish-tuned-4b.sh
#
# Uploads the model directory as-is plus README.md and .gitattributes from
# /tmp/sprout/publish-4b. The catalog entry (sinter llm/catalog) points at
# this repo name; change them together.
set -euo pipefail

REPO="SproutFoundry/qwen3.5-4b-sprout-tuned-mlx-q5"
ORG="${REPO%%/*}"
SRC="${HOME}/.sprout-local/models/qwen3.5-4b-sprout-tuned-mlx-q5"
STAGE="/tmp/sprout/publish-4b"
ENV_FILE="$(cd "$(dirname "$0")/.." && pwd)/../sinter/.env"

# sinter/.env wins over any HF_TOKEN already in the environment: a shell
# often carries the personal read-only token, which would be refused here.
if [ -f "$ENV_FILE" ]; then
	HF_TOKEN="$(sed -nE 's/^(export[[:space:]]+)?HUGGING_FACE_TOKEN=["'"'"']?([^"'"'"'[:space:]]+).*/\2/p' "$ENV_FILE" | head -1)"
	export HF_TOKEN
fi
[ -n "${HF_TOKEN:-}" ] || { echo "set HF_TOKEN to a token with repo.write on $ORG"; exit 1; }

python3 - "$ORG" <<'EOF'
import sys
from huggingface_hub import HfApi
org = sys.argv[1]
w = HfApi().whoami()
tok = w["auth"]["accessToken"]
print("token:", tok.get("displayName"), "| role:", tok.get("role"), "| as:", w.get("name"))
allowed = tok.get("role") in ("write", "admin")
for sc in tok.get("fineGrained", {}).get("scoped", []):
    if sc["entity"].get("name") == org and "repo.write" in sc.get("permissions", []):
        allowed = True
if not allowed:
    sys.exit(f"token lacks repo.write on {org}")
EOF

[ -f "$SRC/model.safetensors" ] || { echo "missing $SRC/model.safetensors"; exit 1; }
[ -f "$STAGE/README.md" ] || { echo "missing $STAGE/README.md"; exit 1; }

rm -rf "$STAGE/model" && mkdir -p "$STAGE/model"
cp "$SRC"/* "$STAGE/model/"
cp "$STAGE/README.md" "$STAGE/.gitattributes" "$STAGE/model/"

hf repo create "$REPO" --repo-type model --public --exist-ok
hf upload "$REPO" "$STAGE/model" . --repo-type model

echo "verifying..."
python3 - "$REPO" <<'EOF'
import sys
from huggingface_hub import HfApi
repo = sys.argv[1]
files = {f.path: f.size for f in HfApi().list_repo_tree(repo, recursive=True) if hasattr(f, "size")}
need = ["model.safetensors", "config.json", "tokenizer.json", "tokenizer_config.json",
        "chat_template.jinja", "generation_config.json", "processor_config.json", "README.md"]
missing = [n for n in need if n not in files]
print("files:", len(files), "| missing:", missing or "none")
print("model.safetensors:", f"{files.get('model.safetensors', 0)/1e9:.2f} GB")
sys.exit(1 if missing else 0)
EOF
echo "published $REPO"
