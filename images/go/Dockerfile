ARG BASE_IMAGE=ghcr.io/jochris/gorvix-base:0.11.0
FROM ${BASE_IMAGE}

ARG TARGETARCH

USER root

ENV GO_VERSION=1.26.5

RUN curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${TARGETARCH}.tar.gz" -o /tmp/go.tar.gz \
    && tar -C /usr/local -xzf /tmp/go.tar.gz \
    && rm /tmp/go.tar.gz

ENV PATH="/usr/local/go/bin:/root/go/bin:${PATH}" \
    GOPATH="/home/container/go" \
    GOBIN="/home/container/go/bin"

USER container
WORKDIR /home/container

CMD ["/bin/bash"]
