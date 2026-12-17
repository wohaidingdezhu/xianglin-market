#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p .build
javac --release 17 -d .build backend/feed/FeedRanker.java
go build -o .build/market ./backend/api
if [ ! -f dist/h5/index.html ]; then npm run build:h5; fi
if [ ! -f dist/ops/index.html ]; then npm run build:ops; fi
exec .build/market
