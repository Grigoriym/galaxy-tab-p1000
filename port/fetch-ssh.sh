#!/bin/bash
# Gets dropbear, its libraries and udhcpd (busybox-extras) from Alpine into $W/ssh, checked against Alpine's
# signing key, and makes the login key. Run once, before port/build.sh.
set -euo pipefail
W=${W:-$HOME/firmware/p1-linux}; S=$W/ssh
U=https://dl-cdn.alpinelinux.org/alpine/latest-stable/main/armv7
KEY=alpine-devel@lists.alpinelinux.org-616adfeb.rsa.pub	# the armv7 one
mkdir -p "$S/dl"; chmod 700 "$S"; rm -rf "$S/root"; mkdir "$S/root"
curl -fsS -o "$S/dl/$KEY" "https://alpinelinux.org/keys/$KEY"
curl -fsS -o "$S/dl/APKINDEX.tar.gz" "$U/APKINDEX.tar.gz"
for p in musl zlib skalibs-libs utmps-libs dropbear busybox-extras; do
	v=$(tar xzOf "$S/dl/APKINDEX.tar.gz" APKINDEX | awk -v RS= -v p="$p" '$0 ~ "\nP:" p "\n"' | sed -n 's/^V://p')
	a=$p-$v.apk
	curl -fsS -o "$S/dl/$a" "$U/$a"
	python3 -I - "$S/dl/$a" "$S/dl/$KEY" <<'P'
# An .apk is three gzip streams: signature, control (.PKGINFO), data
import hashlib, io, re, subprocess, sys, tarfile, tempfile, zlib
raw, parts = open(sys.argv[1], 'rb').read(), []
while raw:
    d = zlib.decompressobj(31)
    out = d.decompress(raw)
    parts.append((raw[:len(raw) - len(d.unused_data)], out))
    raw = d.unused_data
assert len(parts) == 3, len(parts)
def files(b):
    # the first two streams have no end-of-archive block
    t = tarfile.open(fileobj=io.BytesIO(b + bytes(1024)))
    return {m.name: t.extractfile(m).read() for m in t if m.isfile()}
sigs = files(parts[0][1])
name = next(n for n in sigs if n.endswith(sys.argv[2].rsplit('/', 1)[1]))
algo = '-sha256' if name.startswith('.SIGN.RSA256.') else '-sha1'
with tempfile.NamedTemporaryFile() as s, tempfile.NamedTemporaryFile() as c:
    s.write(sigs[name]); s.flush(); c.write(parts[1][0]); c.flush()
    subprocess.run(['openssl', 'dgst', algo, '-verify', sys.argv[2], '-signature', s.name, c.name],
                   check=True, stdout=subprocess.DEVNULL)
want = re.search(rb'^datahash = (\w+)', files(parts[1][1])['.PKGINFO'], re.M)[1].decode()
assert hashlib.sha256(parts[2][0]).hexdigest() == want, 'data does not match the signed hash'
P
	tar xzf "$S/dl/$a" -C "$S/root" --exclude='.*' 2>/dev/null
	echo "$a: signature ok"
done
[ -f "$S/id_ed25519" ] || ssh-keygen -q -t ed25519 -N '' -C galaxy-tab -f "$S/id_ed25519"
