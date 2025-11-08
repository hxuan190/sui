#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

BACKUP_DIR="${BACKUP_DIR:-$PROJECT_ROOT/backups}"
TIMESTAMP=$(date -u '+%Y%m%d_%H%M%S')
DATA_DIR="${DATA_DIR:-$PROJECT_ROOT/data}"
API_KEY_DB="${API_KEY_DB:-$PROJECT_ROOT/api_key.db}"

mkdir -p "$BACKUP_DIR"

echo "==> Database Backup"
echo "    Time:       $TIMESTAMP"
echo "    Backup Dir: $BACKUP_DIR"
echo ""

BACKUP_NAME="backup_${TIMESTAMP}.tar.gz"
BACKUP_PATH="$BACKUP_DIR/$BACKUP_NAME"

echo "==> Creating backup archive..."

TEMP_DIR=$(mktemp -d)
trap "rm -rf $TEMP_DIR" EXIT

if [ -d "$DATA_DIR" ]; then
    echo "    Copying data directory..."
    cp -r "$DATA_DIR" "$TEMP_DIR/"
fi

if [ -f "$API_KEY_DB" ]; then
    echo "    Copying API key database..."
    cp "$API_KEY_DB" "$TEMP_DIR/"
fi

echo "    Creating archive..."
tar -czf "$BACKUP_PATH" -C "$TEMP_DIR" .

BACKUP_SIZE=$(du -h "$BACKUP_PATH" | cut -f1)

echo ""
echo "==> Backup complete!"
echo "    File: $BACKUP_PATH"
echo "    Size: $BACKUP_SIZE"
echo ""

BACKUP_COUNT=$(ls -1 "$BACKUP_DIR"/backup_*.tar.gz 2>/dev/null | wc -l)
echo "==> Total backups: $BACKUP_COUNT"

RETENTION_DAYS="${RETENTION_DAYS:-7}"
if [ "$RETENTION_DAYS" -gt 0 ]; then
    echo "    Cleaning backups older than $RETENTION_DAYS days..."
    find "$BACKUP_DIR" -name "backup_*.tar.gz" -type f -mtime +$RETENTION_DAYS -delete
    REMAINING=$(ls -1 "$BACKUP_DIR"/backup_*.tar.gz 2>/dev/null | wc -l)
    echo "    Remaining backups: $REMAINING"
fi

