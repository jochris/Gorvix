FROM --platform=linux/amd64 ubuntu:24.04

ARG TARGETPLATFORM=linux/amd64
ARG BUILDPLATFORM=linux/amd64

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update \
    && apt-get upgrade -y \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
        wget \
        git \
        unzip \
        zip \
        tar \
        xz-utils \
        gnupg \
        tzdata \
        locales \
        openssh-client \
        iproute2 \
        jq \
    && sed -i 's/# en_US.UTF-8 UTF-8/en_US.UTF-8 UTF-8/' /etc/locale.gen \
    && locale-gen \
    && update-locale \
    && rm -rf /var/lib/apt/lists/*

RUN groupadd -g 1001 container \
    && useradd -m -u 1001 -g container -s /bin/bash container \
    && mkdir -p /home/container \
    && chown -R container:container /home/container

ENV USER=container \
    HOME=/home/container \
    LC_ALL=en_US.UTF-8 \
    LANG=en_US.UTF-8 \
    DEBIAN_FRONTEND=

USER container
WORKDIR /home/container

CMD ["/bin/bash"]
