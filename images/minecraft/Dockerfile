FROM eclipse-temurin:21-jre-jammy

RUN groupadd -g 1001 container \
    && useradd -m -u 1001 -g container -s /bin/bash container \
    && mkdir -p /home/container \
    && chown -R container:container /home/container

USER container
WORKDIR /home/container

CMD ["/bin/bash"]
