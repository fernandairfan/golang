#!/bin/bash
set -e
cd /root/fansstorevpn_go
go build -o fansstorevpn ./cmd/fansstorevpn
./fansstorevpn
