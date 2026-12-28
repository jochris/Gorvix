FROM --platform=linux/amd64 ghcr.io/gorvix/base:0.11.0

ARG TARGETPLATFORM=linux/amd64
ARG BUILDPLATFORM=linux/amd64

USER root

ENV PYTHON_VERSION=3.14

RUN apt-get update \
    && apt-get install -y --no-install-recommends software-properties-common \
    && add-apt-repository -y ppa:deadsnakes/ppa \
    && apt-get update \
    && apt-get install -y --no-install-recommends \
        python${PYTHON_VERSION} \
        python${PYTHON_VERSION}-venv \
        python${PYTHON_VERSION}-dev \
        build-essential \
    && curl -fsSL https://bootstrap.pypa.io/get-pip.py -o /tmp/get-pip.py \
    && python${PYTHON_VERSION} /tmp/get-pip.py --break-system-packages \
    && rm /tmp/get-pip.py \
    && rm -rf /var/lib/apt/lists/*

RUN ln -sf /usr/bin/python${PYTHON_VERSION} /usr/local/bin/python \
    && ln -sf /usr/bin/python${PYTHON_VERSION} /usr/local/bin/python3 \
    && ln -sf /usr/local/bin/pip3.14 /usr/local/bin/pip

USER container
WORKDIR /home/container

CMD ["/bin/bash"]
