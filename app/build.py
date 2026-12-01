import base64, json, sys
src, ru_txt, en_txt, out = sys.argv[1:5]
def enc(path):
    lines=[l.strip() for l in open(path, encoding='utf-8') if l.strip()]
    return len(lines), base64.b64encode(json.dumps(lines, ensure_ascii=False).encode('utf-8')).decode()[::-1]
nr,er=enc(ru_txt); ne,ee=enc(en_txt)
html=open(src, encoding='utf-8').read()
assert html.count('__CMP_RU__')==1 and html.count('__CMP_EN__')==1
open(out,'w',encoding='utf-8').write(html.replace('__CMP_RU__', er).replace('__CMP_EN__', ee))
print(nr,'ru /',ne,'en fallbacks;', len(html.splitlines()), 'lines')
