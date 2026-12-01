#!/bin/sh
# Builds dist/HeatUp-Setup.exe (Windows x64) from any OS with Go 1.24+ and Python 3 + Pillow.
set -e
cd "$(dirname "$0")"
mkdir -p assets dist
python3 ../app/build.py ../app/src.html ../app/compliments_ru.txt ../app/compliments_en.txt assets/app.html
python3 - <<'PY'
import base64, io
from PIL import Image
im = Image.open('../app/icon.png').convert('RGBA').resize((192, 192), Image.LANCZOS)
b = io.BytesIO(); im.save(b, 'PNG', optimize=True)
uri = 'data:image/png;base64,' + base64.b64encode(b.getvalue()).decode()
open('assets/setup.html', 'w', encoding='utf-8').write(open('setup_src.html', encoding='utf-8').read().replace('__ICON__', uri))
PY
python3 gen_res.py ../app/icon.png assets/icon.ico rsrc_windows_amd64.syso >/dev/null
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/HeatUp-Setup.exe .
echo "built windows/dist/HeatUp-Setup.exe"
