FROM --platform=linux/amd64 ghcr.io/gorvix/base:latest

ARG TARGETPLATFORM=linux/amd64
ARG BUILDPLATFORM=linux/amd64

USER root

ENV NODE_VERSION=26.7.0

RUN apt-get update \
    && apt-get install -y --no-install-recommends libatomic1 \
    && rm -rf /var/lib/apt/lists/*

RUN curl -fsSL "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-x64.tar.xz" -o /tmp/node.tar.xz \
    && tar -C /usr/local --strip-components=1 -xJf /tmp/node.tar.xz \
    && rm /tmp/node.tar.xz

RUN npm install -g yarn pnpm \
    && npm update -g npm

USER container
WORKDIR /home/container

CMD ["/bin/bash"]
