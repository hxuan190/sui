#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

BACKUP_DIR="${BACKUP_DIR:-$PROJECT_ROOT/backups}"
DATA_DIR="${DATA_DIR:-$PROJECT_ROOT/data}"
API_KEY_DB="${API_KEY_DB:-$PROJECT_ROOT/api_key.db}"

if [ $# -eq 0 ]; then
    echo "==> Available backups:"
    echo ""
    ls -lh "$BACKUP_DIR"/backup_*.tar.gz 2>/dev/null || echo "No backups found"
    echo ""
    echo "Usage: $0 <backup_file>"
    echo "Example: $0 backup_20251028_120000.tar.gz"
    exit 1
fi

BACKUP_FILE="$1"

if [[ "$BACKUP_FILE" != /* ]]; then
    BACKUP_FILE="$BACKUP_DIR/$BACKUP_FILE"
fi

if [ ! -f "$BACKUP_FILE" ]; then
    echo "ERROR: Backup file not found: $BACKUP_FILE"
    exit 1
fi

echo "==> Database Restore"
echo "    Backup: $BACKUP_FILE"
echo "    Size:   $(du -h "$BACKUP_FILE" | cut -f1)"
echo ""

read -p "This will overwrite existing data. Continue? (yes/no): " CONFIRM
if [ "$CONFIRM" != "yes" ]; then
    echo "Restore cancelled."
    exit 0
fi

echo ""
echo "==> Creating safety backup of current data..."
SAFETY_BACKUP="$BACKUP_DIR/pre_restore_$(date -u '+%Y%m%d_%H%M%S').tar.gz"
TEMP_DIR=$(mktemp -d)
trap "rm -rf $TEMP_DIR" EXIT

if [ -d "$DATA_DIR" ]; then
    cp -r "$DATA_DIR" "$TEMP_DIR/"
fi
if [ -f "$API_KEY_DB" ]; then
    cp "$API_KEY_DB" "$TEMP_DIR/"
fi
tar -czf "$SAFETY_BACKUP" -C "$TEMP_DIR" . 2>/dev/null || true
echo "    Safety backup: $SAFETY_BACKUP"

echo ""
echo "==> Removing current data..."
rm -rf "$DATA_DIR"
rm -f "$API_KEY_DB"

echo "==> Extracting backup..."
mkdir -p "$PROJECT_ROOT"
tar -xzf "$BACKUP_FILE" -C "$PROJECT_ROOT"

echo ""
echo "==> Restore complete!"
echo ""
echo "Restored files:"
[ -d "$DATA_DIR" ] && echo "  ✓ data/"
[ -f "$API_KEY_DB" ] && echo "  ✓ api_key.db"

