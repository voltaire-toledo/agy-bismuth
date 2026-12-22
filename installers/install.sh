#!/usr/bin/env bash
#
# Installs the agy-bismuth plugin and configures the fast statusline for macOS/Linux.
#
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_SOURCE="$(dirname "$SCRIPT_DIR")"
PLUGINS_DIR="$HOME/.gemini/config/plugins"
TARGET_DIR="$PLUGINS_DIR/agy-bismuth"
SETTINGS_FILE="$HOME/.gemini/antigravity-cli/settings.json"

echo "==> Installing agy-bismuth..."

echo "==> Building Go statusline binary..."
(cd "$PLUGIN_SOURCE" && go build -ldflags="-s -w" -o ./scripts/statusline ./cmd/statusline)

# 1. Ensure plugins directory exists
mkdir -p "$PLUGINS_DIR"

# 2. Symlink plugin
if [ -L "$TARGET_DIR" ] || [ -e "$TARGET_DIR" ]; then
    echo "Refreshing existing plugin link at $TARGET_DIR..."
    rm -rf "$TARGET_DIR"
fi

ln -s "$PLUGIN_SOURCE" "$TARGET_DIR"
echo "[+] Linked $PLUGIN_SOURCE -> $TARGET_DIR"

# 3. Configure statusline in settings.json
if [ -f "$SETTINGS_FILE" ]; then
    echo "==> Updating settings.json with compiled Go plugin statusline..."
    STATUSLINE_BIN="$TARGET_DIR/scripts/statusline"
    
    python3 -c "
import json
with open('$SETTINGS_FILE', 'r') as f:
    data = json.load(f)
data['statusLine'] = {
    'type': 'command',
    'command': '$STATUSLINE_BIN'
}
with open('$SETTINGS_FILE', 'w') as f:
    json.dump(data, f, indent=2)
" || echo "Warning: Failed to update settings.json automatically."
    echo "[+] Statusline configured in settings.json: $STATUSLINE_BIN"
fi

echo -e "\n[✓] agy-bismuth installed successfully!"
echo "Restart any active Antigravity CLI sessions to see the new statusline."
