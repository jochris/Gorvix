FROM --platform=linux/amd64 ghcr.io/gorvix/base:latest

ARG TARGETPLATFORM=linux/amd64
ARG BUILDPLATFORM=linux/amd64

USER root

ENV JAVA_VERSION=25 \
    MAVEN_VERSION=3.9.16 \
    GRADLE_VERSION=9.7.0

RUN apt-get update \
    && apt-get install -y --no-install-recommends openjdk-${JAVA_VERSION}-jdk-headless \
    && curl -fsSL "https://dlcdn.apache.org/maven/maven-3/${MAVEN_VERSION}/binaries/apache-maven-${MAVEN_VERSION}-bin.tar.gz" -o /tmp/maven.tar.gz \
    && tar -C /opt -xzf /tmp/maven.tar.gz \
    && ln -sf /opt/apache-maven-${MAVEN_VERSION} /opt/maven \
    && rm /tmp/maven.tar.gz \
    && curl -fsSL "https://services.gradle.org/distributions/gradle-${GRADLE_VERSION}-bin.zip" -o /tmp/gradle.zip \
    && unzip -q /tmp/gradle.zip -d /opt \
    && ln -sf /opt/gradle-${GRADLE_VERSION} /opt/gradle \
    && rm /tmp/gradle.zip \
    && rm -rf /var/lib/apt/lists/*

ENV PATH="/opt/maven/bin:/opt/gradle/bin:${PATH}"

USER container
WORKDIR /home/container

CMD ["/bin/bash"]
