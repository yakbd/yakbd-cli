# Keyman Core and its LDML unit runner (core/tests/unit/ldml), built from a pinned Keyman release (MIT).
# The runner's folder compiles its test keyboards at configure time with kmc: the npm package of the same
# version stands in for the developer/src/kmc source folder, and the other unit test folders (which need
# more of the developer tree at configure time) are left out, so only Keyman Core and the runner are built.
FROM debian:trixie
ARG KEYMAN_TAG=release@18.0.255
ARG KEYMAN_COMMIT=0feafb7e68ef7fbb3ac2a3a6ccaf9caa94d8dfed
ARG KMC_VERSION=18.0.255
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates git build-essential meson \
      ninja-build pkg-config libicu-dev python3 nodejs npm && rm -rf /var/lib/apt/lists/*
RUN npm install -g "@keymanapp/kmc@${KMC_VERSION}"
RUN git clone --depth 1 --branch "${KEYMAN_TAG}" https://github.com/keymanapp/keyman.git /keyman \
 && test "$(git -C /keyman rev-parse HEAD)" = "${KEYMAN_COMMIT}"
WORKDIR /keyman/core
RUN mkdir -p resources && cp ../resources/build/meson/standard.meson.build resources/meson.build \
 && rm -rf ../developer/src/kmc && ln -s "$(npm root -g)/@keymanapp/kmc" ../developer/src/kmc \
 && sed -i "/^subdir('\(json\|utftest\|kmnkbd\|kmx\)')/d" tests/unit/meson.build \
 && sed -i "/subdir('invalid-keyboards')/d" tests/unit/ldml/meson.build \
 && meson setup build/arch/release --buildtype release \
 && ninja -C build/arch/release tests/unit/ldml/ldml \
 && ln -s /keyman/core/build/arch/release/tests/unit/ldml/ldml /usr/local/bin/ldml
