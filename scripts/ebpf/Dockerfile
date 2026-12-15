FROM ubuntu@sha256:9a04f13b3f80ef056361e30868593b1cfd2279fe19e4081cb93a90bf56819d6a

ARG DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    clang-18=1:18.1.3-1ubuntu1 \
    llvm-18=1:18.1.3-1ubuntu1 \
    libbpf-dev=1:1.3.0-2ubuntu0.1 \
    libbpf1=1:1.3.0-2ubuntu0.1 \
    ca-certificates \
    curl \
    xz-utils \
    && rm -rf /var/lib/apt/lists/*

RUN curl -fsSL https://go.dev/dl/go1.27.5.linux-amd64.tar.gz -o /tmp/go.tgz \
    && echo "174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91  /tmp/go.tgz" | sha256sum -c - \
    && tar -C /usr/local -xzf /tmp/go.tgz \
    && rm /tmp/go.tgz

ENV PATH="/usr/local/go/bin:${PATH}" \
    GOTOOLCHAIN=go1.27.5 \
    GOFLAGS=-mod=mod \
    GOTELEMETRY=off
WORKDIR /src
