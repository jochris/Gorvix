FROM node:22-bookworm-slim

COPY --from=oven/bun:1-debian /usr/local/bin/bun /usr/local/bin/bun

RUN apt-get update \
    && apt-get install -y --no-install-recommends ffmpeg git python3 make g++ ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && ln -s /usr/local/bin/bun /usr/local/bin/bunx \
    && groupadd -g 1001 container \
    && useradd -m -u 1001 -g container -s /bin/bash container \
    && mkdir -p /home/container \
    && chown -R container:container /home/container

USER container
WORKDIR /home/container

CMD ["/bin/bash"]
