# Build the manager binary
FROM golang:1.26.11 as builder

RUN apt-get update && \
    apt-get install -y --no-install-recommends libsystemd-dev

WORKDIR /workspace

COPY . .



# Build
# the GOARCH has not a default value to allow the binary be built according to the host where the command
# was called. For example, if we call make docker-build in a local env which has the Apple Silicon M1 SO
# the docker BUILDPLATFORM arg will be linux/arm64 when for Apple x86 it will be linux/amd64. Therefore,
# by leaving it empty we can ensure that the container and binary shipped on it will have the same platform.

RUN CGO_ENABLED=1 go build -ldflags="-s -w"  -o /usr/bin/node-problem-detector-for-sail cmd/main.go && \
    CGO_ENABLED=1 go build -ldflags="-s -w"  -o /usr/bin/dmesg-mocker cmd/dmesg-mocker/main.go

# Use distroless as minimal base image to package the manager binary
# Refer to https://github.com/GoogleContainerTools/distroless for more details
FROM debian:12-slim
WORKDIR /root

RUN mkdir -pv /usr/share/node-problem-detector-for-sail/examples/.bin && \
    mkdir -pv /usr/share/node-problem-detector-for-sail/examples/config && \
    mkdir -pv /opt/ppu/lib /opt/ppu/deps

ADD sample-config.yaml /usr/share/node-problem-detector-for-sail/examples/config/sample-config.yaml

RUN apt-get update && \
    apt-get upgrade -y && \
    apt-get install -y --no-install-recommends ca-certificates sqlite3  pciutils tzdata curl && \
    apt-get upgrade -y && \
    rm -rf /var/lib/apt/lists/* /var/cache/apt/ && \
    cp /usr/share/zoneinfo/Asia/Shanghai /etc/timezone && \
    echo "only include root and nobody user" && \
    echo "root:x:0:0:root:/root:/bin/bash\nnobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin" | tee /etc/passwd && \
    echo "root:x:0:\nnogroup:x:65534:" | tee /etc/group && \
    echo "remove bins" && \
    echo "ulimit -c 0" >> /etc/profile && \
    mkdir /bin_bak && \
    cp /bin/rm /bin_bak && \
    cp /usr/bin/lspci /bin_bak && \
    cp /usr/bin/cp /bin_bak && \
    cp /usr/bin/sqlite3 /bin_bak && \
    cp /usr/bin/curl /bin_bak && \
    /bin_bak/rm -rf /usr/lib/apt/apt-helper  && \
    /bin_bak/rm -rf /var/lib/dpkg/info/bash.preinst  && \
    /bin_bak/rm -rf /usr/lib/apt/methods/*  && \
    /bin_bak/rm -rf /usr/local/sbin/* && \
    /bin_bak/rm -rf /usr/local/bin/* && \
    /bin_bak/rm -rf /usr/sbin/* && \
    /bin_bak/rm -rf /usr/bin/* && \
    /bin_bak/rm -rf /bin/* && \
    /bin_bak/rm -rf /sbin/* && \
    /bin_bak/rm -rf /bin_bak/rm && \
    /bin_bak/cp -a /bin_bak/* /usr/bin


COPY --from=builder /usr/bin/node-problem-detector-for-sail /usr/bin/node-problem-detector-for-sail
COPY --from=builder /usr/bin/dmesg-mocker /usr/share/node-problem-detector-for-sail/examples/.bin

# The image intentionally ships no PPU management libraries. libhgml.so is loaded from the
# node through the configured /host/usr/lib64 and /host/usr/lib search paths. Its private
# dependency (libuki.so) is synced from the node into /opt/ppu/deps at startup.
ENV LD_LIBRARY_PATH=/opt/ppu/deps
