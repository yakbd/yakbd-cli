# KeymanWeb (MIT; the release engine files of the pinned version from Keyman's CDN, checked by SHA-256) and
# headless Chromium from Debian trixie, for the touch venue. Build context: tools/.
FROM debian:trixie
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      chromium fonts-dejavu-core ca-certificates curl && rm -rf /var/lib/apt/lists/*
ARG KMW_VERSION=18.0.255
RUN set -e; mkdir -p /opt/kmw/engine/osk; cd /opt/kmw/engine; \
    for f in keymanweb.js osk/kmwosk.css osk/globe-hint.css osk/keymanweb-osk.ttf; do \
      curl -sSf -o "$f" "https://s.keyman.com/kmw/engine/${KMW_VERSION}/$f"; done; \
    printf '%s\n' \
      'ea7c460fc90c6dd75401738c3665664723daaad46fc6567dfcf6974a2ed73ea8  keymanweb.js' \
      '8d803ca36ae42a73802a07d027874218c9592e3fc6653e6c814a2f4d883b6ed1  osk/kmwosk.css' \
      'cfecfb36eb38c81a9d7081063ca9ae6c6aadc982a08bcc37a6f8e4ed125ba647  osk/globe-hint.css' \
      '637ba78b50a42ac3af79e37ef8138a05a9136ecb192dab73d2191246aac6fb54  osk/keymanweb-osk.ttf' | sha256sum -c; \
    echo "${KMW_VERSION}" > /opt/kmw/VERSION
