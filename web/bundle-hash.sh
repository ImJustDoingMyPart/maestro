#!/usr/bin/env bash
# Da un hash del bundle que no depende de los nombres de los chunks, para
# confirmar que un cambio (por ejemplo, agregar tipos) no tocó lo que llega
# al navegador. Arma el bundle con Vite en una carpeta temporal, numera los
# chunks en el orden en que aparecen nombrados (primero en main.js, después
# en los demás), cambia cada nombre con hash por chunk-N.js, concatena
# main.js, main.css y los chunks en ese orden y da el sha256.
#
# Uso, desde web/: ./bundle-hash.sh (antes y después del cambio).
set -euo pipefail
cd "$(dirname "$0")"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
node node_modules/vite/bin/vite.js build --logLevel error --emptyOutDir --outDir "$out" >/dev/null

order=()
queue=(main.js)
while ((${#queue[@]})); do
  f=${queue[0]}
  queue=("${queue[@]:1}")
  for c in $(grep -o 'chunk-[A-Za-z0-9_-]*\.js' "$out/$f" | awk '!seen[$0]++'); do
    [[ " ${order[*]-} " == *" $c "* ]] && continue
    order+=("$c")
    queue+=("$c")
  done
done
# Un chunk que nadie nombra también cuenta, al final y por nombre.
for f in "$out"/chunk-*.js; do
  c=$(basename "$f")
  [[ " ${order[*]-} " == *" $c "* ]] || order+=("$c")
done

script=""
for i in "${!order[@]}"; do
  script+="s/${order[$i]//./\\.}/chunk-$i.js/g;"
done
for f in main.js main.css "${order[@]}"; do
  sed "$script" "$out/$f"
done | sha256sum | cut -d' ' -f1
