ARG BASE_IMAGE=ghcr.io/jochris/gorvix-base:0.11.0
FROM ${BASE_IMAGE}

ARG TARGETARCH

USER root

ENV NODE_VERSION=26.7.0

RUN apt-get update \
    && apt-get install -y --no-install-recommends libatomic1 \
    && rm -rf /var/lib/apt/lists/*

RUN case "${TARGETARCH}" in amd64) NODE_ARCH=x64 ;; arm64) NODE_ARCH=arm64 ;; *) echo "unsupported arch ${TARGETARCH}" >&2; exit 1 ;; esac \
    && curl -fsSL "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-${NODE_ARCH}.tar.xz" -o /tmp/node.tar.xz \
    && tar -C /usr/local --strip-components=1 -xJf /tmp/node.tar.xz \
    && rm /tmp/node.tar.xz

RUN npm install -g yarn pnpm \
    && npm update -g npm

USER container
WORKDIR /home/container

CMD ["/bin/bash"]
