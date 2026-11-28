# kmc, Keyman's command-line compiler (MIT, npm @keymanapp/kmc), pinned.
FROM node:22.23.5-bookworm-slim
ARG KMC_VERSION=18.0.255
RUN npm install -g "@keymanapp/kmc@${KMC_VERSION}" && kmc --version
