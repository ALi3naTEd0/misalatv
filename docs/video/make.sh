#!/bin/bash
# The demo video of the landing (site/video/demo.mp4) and the README's animated
# picture (docs/img/demo.webp): the dashboard as built in this repository, with
# invented data and an open film, drawn frame by frame. Needs Chrome, node, the
# dashboard's packages (npm ci in misalatv/web), ffmpeg with libwebp, and about two minutes. A folder is used for the frames.
#   docs/video/make.sh            the whole video
#   docs/video/make.sh look       one picture every two seconds, to look at
set -euo pipefail
cd "$(dirname "$0")"
R=$(git rev-parse --show-toplevel)
W=${VIDEO_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/misalatv-video}
mkdir -p "$W/img"

# Sintel, Big Buck Bunny and Cosmos Laundromat, by the Blender Foundation (CC BY)
for x in original/msqeiEyIRpPAtrCeRGFNZQ9tkJL.jpg w500/p3NwyW8Jf5AGmKk5B0K69MhiMWv.png w342/l98Zns4oQe1BSvbF4hJ8oL6VSf0.jpg \
  w1280/xtdybjRRZ15mCrPOvEld305myys.jpg w342/i9jJzvoXET4D9pOkoEwncSdNNER.jpg w1280/f2wABsgj2lIR2dkDEfBZX8p4Iyk.jpg w342/5ZXi0oitpEgAdoJglFTc5SZF9nt.jpg; do
  [ -s "$W/img/${x##*/}" ] || curl -sf -o "$W/img/${x##*/}" "https://image.tmdb.org/t/p/$x"
done

PYTHONDONTWRITEBYTECODE=1 PYTHONPATH="$R/docs/brand" python3 -c '
import make, pathlib, sys
s = pathlib.Path("stage.html").read_text()
assert s.count("<!--LOCKUP-->") == 1
pathlib.Path(sys.argv[1]).write_text(s.replace("<!--LOCKUP-->", make.lockup(118)))' "$W/stage.html"

(cd "$R/misalatv/web" && npx rolldown src/lib/logos.ts --format esm --file "$W/logos.js" >/dev/null)

VIDEO_DIR=$W node serve.mjs & S=$!
trap 'kill $S' EXIT
sleep 1

if [ "${1:-}" = look ]; then
  mkdir -p "$W/look"
  VIDEO_DIR=$W node shoot.mjs 9461 0.5 0 33.6 1 0 "$W/look"
  magick montage "$W"/look/*.jpg -tile 4x -geometry 640x360+4+4 "$W/look.jpg"
  echo "$W/look.jpg"; exit
fi

F=$(mktemp -d "$W/frames-XXXX"); p=()
for i in 0 1 2 3; do VIDEO_DIR=$W node shoot.mjs $((9461 + i)) 30 0 33.6 4 $i "$F" & p+=($!); done
wait "${p[@]}"
[ "$(ls "$F" | wc -l)" = 1008 ] || { echo "frames are missing in $F"; exit 1; }
ffmpeg -v error -y -framerate 30 -i "$F/%05d.jpg" -c:v libx264 -preset slow -crf 18 -pix_fmt yuv420p -color_primaries bt709 -color_trc bt709 -colorspace bt709 -vf "scale=out_color_matrix=bt709:out_range=tv" -movflags +faststart "$W/full.mp4"
ffmpeg -v error -y -i "$W/full.mp4" -an -c:v libx264 -preset slow -crf 25 -pix_fmt yuv420p -movflags +faststart "$R/site/video/demo.mp4" & a=$!
ffmpeg -v error -y -i "$W/full.mp4" -vf "fps=10,scale=800:-1:flags=lanczos" -c:v libwebp_anim -q:v 55 -compression_level 5 -loop 0 "$R/docs/img/demo.webp" & b=$!
wait $a; wait $b
echo "frames in $F"; ls -la "$R/site/video/demo.mp4" "$R/docs/img/demo.webp"
