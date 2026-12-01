"""Build icon.ico and a COFF .syso with RT_ICON / RT_GROUP_ICON / RT_MANIFEST for Go (windows/amd64)."""
import io, struct, sys
from PIL import Image

src, ico_out, syso_out = sys.argv[1:4]
im = Image.open(src).convert('RGBA')
SIZES = [16, 20, 24, 32, 40, 48, 64, 96, 128, 256]
pngs = []
for s in SIZES:
    b = io.BytesIO()
    im.resize((s, s), Image.LANCZOS).save(b, 'PNG', optimize=True)
    pngs.append(b.getvalue())

# .ico file
hdr = struct.pack('<HHH', 0, 1, len(SIZES))
off = 6 + 16 * len(SIZES)
ents, blobs = b'', b''
for s, d in zip(SIZES, pngs):
    ents += struct.pack('<BBBBHHII', s % 256, s % 256, 0, 0, 1, 32, len(d), off + len(blobs))
    blobs += d
open(ico_out, 'wb').write(hdr + ents + blobs)

MANIFEST = b'''<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="HeatUp.App" version="1.0.0.0" processorArchitecture="amd64"/>
  <description>Heat Up</description>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2, PerMonitor</dpiAwareness>
    </windowsSettings>
  </application>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
</assembly>
'''

grp = struct.pack('<HHH', 0, 1, len(SIZES))
for i, (s, d) in enumerate(zip(SIZES, pngs)):
    grp += struct.pack('<BBBBHHIH', s % 256, s % 256, 0, 0, 1, 32, len(d), i + 1)

LANG = 0x0409
# type -> list of (id, data)
res = {3: [(i + 1, d) for i, d in enumerate(pngs)], 14: [(1, grp)], 24: [(1, MANIFEST)]}

def dirhdr(n):
    return struct.pack('<IIHHHH', 0, 0, 0, 0, 0, n)

# layout: root dir, type dirs, name dirs (lang level), data entries, data
types = sorted(res)
root_size = 16 + 8 * len(types)
type_dirs = {t: 16 + 8 * len(res[t]) for t in types}
names = [(t, i, d) for t in types for (i, d) in sorted(res[t])]
lang_dir_size = 16 + 8
pos = root_size
type_off = {}
for t in types:
    type_off[t] = pos; pos += type_dirs[t]
lang_off = {}
for (t, i, d) in names:
    lang_off[(t, i)] = pos; pos += lang_dir_size
entry_off = {}
for (t, i, d) in names:
    entry_off[(t, i)] = pos; pos += 16
data_off = {}
for (t, i, d) in names:
    pos = (pos + 7) & ~7
    data_off[(t, i)] = pos; pos += len(d)
total = (pos + 7) & ~7

buf = bytearray(total)
def put(o, b): buf[o:o + len(b)] = b
relocs = []
put(0, dirhdr(len(types)))
for k, t in enumerate(types):
    put(16 + 8 * k, struct.pack('<II', t, 0x80000000 | type_off[t]))
for t in types:
    o = type_off[t]; items = sorted(res[t])
    put(o, dirhdr(len(items)))
    for k, (i, d) in enumerate(items):
        put(o + 16 + 8 * k, struct.pack('<II', i, 0x80000000 | lang_off[(t, i)]))
for (t, i, d) in names:
    o = lang_off[(t, i)]
    put(o, dirhdr(1))
    put(o + 16, struct.pack('<II', LANG, entry_off[(t, i)]))
    e = entry_off[(t, i)]
    put(e, struct.pack('<IIII', data_off[(t, i)], len(d), 0, 0))
    relocs.append(e)
    put(data_off[(t, i)], d)

# COFF object
NSEC = 1
raw_ptr = 20 + 40 * NSEC
reloc_ptr = raw_ptr + total
sym_ptr = reloc_ptr + 10 * len(relocs)
fh = struct.pack('<HHIIIHH', 0x8664, NSEC, 0, sym_ptr, 1, 0, 0)
sh = struct.pack('<8sIIIIIIHHI', b'.rsrc\0\0\0', 0, 0, total, raw_ptr, reloc_ptr, 0, len(relocs), 0, 0x40000040)
rel = b''.join(struct.pack('<IIH', r, 0, 3) for r in relocs)
sym = struct.pack('<8sIhHBB', b'.rsrc\0\0\0', 0, 1, 0, 3, 0)
strtab = struct.pack('<I', 4)
open(syso_out, 'wb').write(fh + sh + bytes(buf) + rel + sym + strtab)
print('ico', len(hdr + ents + blobs), 'syso', len(fh + sh + buf + rel + sym + strtab), 'relocs', len(relocs))
