# ibus-keyman (Keyman for Linux, MIT) from Debian trixie, Xvfb, and the X11 helpers of tools/xkb-check
# (XTest key presses by key code, a GTK 4 window that writes what it gets). Build context: tools/.
FROM debian:trixie
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      ibus ibus-gtk4 ibus-keyman keyman dbus dbus-x11 xvfb x11-xkb-utils libgtk-4-dev libxtst-dev libx11-dev \
      build-essential pkg-config locales ca-certificates procps \
 && rm -rf /var/lib/apt/lists/* \
 && sed -i 's/^# *en_US.UTF-8/en_US.UTF-8/' /etc/locale.gen && locale-gen
# km-package-install of keyman 18.0.235 imports pkg_resources, which the package does not depend on (measured).
# KEYMAN_NOSENTRY: no error reports to Keyman's Sentry from the tools.
RUN apt-get update && apt-get install -y --no-install-recommends python3-pkg-resources && rm -rf /var/lib/apt/lists/*
COPY xkb-check/src/xtestkeys.c xkb-check/src/gtkread.c /opt/keyman-check/src/
RUN mkdir -p /opt/keyman-check/bin && cd /opt/keyman-check/src \
 && cc -O2 -Wall -o ../bin/xtestkeys xtestkeys.c $(pkg-config --cflags --libs x11 xtst) \
 && cc -O2 -Wall -o ../bin/gtkread gtkread.c $(pkg-config --cflags --libs gtk4)
ENV KEYMAN_NOSENTRY=1
RUN useradd -m tester
