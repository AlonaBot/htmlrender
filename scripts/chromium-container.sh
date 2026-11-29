#!/bin/sh
# 默认 Docker 环境缺少 Chromium 所需命名空间，由专用容器提供运行隔离。
exec /usr/bin/chromium --no-sandbox "$@"
