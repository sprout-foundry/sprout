import json
import os
import shutil
import sys
from pathlib import Path

provider = os.environ.get("SPROUT_DOCKER_PROVIDER", "").strip()
model = os.environ.get("SPROUT_DOCKER_MODEL", "").strip()
src = Path(sys.argv[1]).expanduser()
dst = Path(sys.argv[2]) / ".config" / "sprout"
config = src / "config.json"
dst.mkdir(parents=True, exist_ok=True)

data = {}
if config.is_file():
    try:
        data = json.loads(config.read_text())
    except (OSError, json.JSONDecodeError) as exc:
        raise SystemExit(f"could not read config.json: {exc}")
    if not isinstance(data, dict):
        raise SystemExit("config.json is not an object")

allowed = {
    "version",
    "reasoning_effort",
    "context_mode",
    "api_timeouts",
    "auto_risk_judge",
    "daemon_multi_session",
    "computer_use",
    "change_tracking",
    "enable_zsh_command_detection",
    "auto_execute_detected_commands",
    "wakeup",
    "commit_attribution",
    "subagent_max_parallel",
    "subagent_parallel_enabled",
}
data = {key: value for key, value in data.items() if key in allowed}

if provider:
    data["last_used_provider"] = provider
    data["provider_priority"] = [provider]
    data["subagent_provider"] = provider
    if model:
        data["subagent_model"] = model
        data["provider_models"] = {provider: model}
    else:
        data.pop("subagent_model", None)
        data.pop("provider_models", None)

(dst / "config.json").write_text(json.dumps(data, indent=2) + "\n")
hotkeys = src / "hotkeys.json"
if hotkeys.is_file():
    shutil.copy2(hotkeys, dst / "hotkeys.json")
