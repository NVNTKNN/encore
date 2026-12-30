#!/bin/sh
# Makes logo.png (inside the app) and bootlogo.bmp (for the Brick's boot storage).
cd "$(dirname "$0")" || exit 1
python3 make.py > logo.html
"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --headless --disable-gpu --hide-scrollbars --force-device-scale-factor=1 --window-size=1024,768 --allow-file-access-from-files --screenshot="$PWD/logo.png" "file://$PWD/logo.html" 2>&1 | tail -1
ffmpeg -loglevel error -y -i logo.png -pix_fmt bgr24 bootlogo.bmp
