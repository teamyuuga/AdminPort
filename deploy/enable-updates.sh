#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
systemctl is-active --quiet adminport
for file in /usr/local/sbin/adminport-update.py /etc/systemd/system/adminport-update.{service,timer}; do
    [[ ! -e $file && ! -L $file ]] || { echo "Already present: $file"; exit 1; }
done
sudo install -m 0644 update.py /usr/local/sbin/adminport-update.py
sudo install -m 0644 adminport-update.{service,timer} /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl start adminport-update.service
sudo systemctl enable --now adminport-update.timer
sudo systemctl --no-pager list-timers adminport-update.timer
