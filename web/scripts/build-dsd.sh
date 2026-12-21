#!/bin/sh
# Run in the pinned Emscripten image. Only the player worker loads this variant.
set -eu
mkdir -p /src/build /out
cd /src
download() {
  curl -fsSL --retry 3 "$1" -o "$2"
  echo "$3  $2" | sha256sum -c -
}
download https://codeload.github.com/Yahweasel/libav.js/tar.gz/22bf5c386eb846db97b3a23ef617e4bc421f565e libav.tar.gz 2147195be546567bfcf498d78f885ea4cb05d86152eb9d154f06c1cffd33a37b
tar xzf libav.tar.gz --strip-components=1
download https://ffmpeg.org/releases/ffmpeg-9.0.2.tar.xz build/ffmpeg-9.0.2.tar.xz 8c3850283eb25fa026482078a04051e0be17347b09ef81a0849bec15a96e002e
download https://codeload.github.com/Yahweasel/emfiberthreads/tar.gz/refs/tags/v1.3 build/emfiberthreads-1.3.tar.gz 0fe933d7742de3b3213608e0fb087a1ae0d060604d5835f7c9cdfcee0fc8cbcb
npm ci --ignore-scripts --no-audit
(cd configs && node mkconfig.js dsd '["avformat","avcodec","avfilter","swresample","demuxer-iff","demuxer-dsf","decoder-dsd_lsbf_planar","decoder-dsd_msbf_planar","decoder-dsd_msbf","decoder-dsd_lsbf","decoder-dst","filter-aresample","filter-abuffer","filter-abuffersink","filter-anull","filter-aformat"]')
make -j8 dist/libav-6.11.9.0.2-dsd.wasm.mjs dist/libav-6.11.9.0.2-dsd.mjs
cp dist/* /out/
