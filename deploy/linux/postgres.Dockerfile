# Build against glibc 2.31 so the same binaries work on older LTS distributions.
FROM debian:bullseye-slim AS build
RUN sed -i 's|deb.debian.org/debian-security|archive.debian.org/debian-security|; /bullseye-updates/d' /etc/apt/sources.list && \
    apt-get update && apt-get install -y --no-install-recommends \
    gcc libc6-dev make bison flex bzip2 && rm -rf /var/lib/apt/lists/*
RUN apt-get update && apt-get install -y --no-install-recommends perl && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY postgresql.tar.bz2 .
RUN tar -xjf postgresql.tar.bz2 --strip-components=1 && \
    ./configure --prefix=/opt/solomast/pgsql --without-icu --without-readline --without-zlib && \
    make -s -j6 && make -s install-strip DESTDIR=/out && \
    cd /out/opt/solomast/pgsql && \
    cp /src/COPYRIGHT . && rm -rf include share/doc lib/*.a lib/pkgconfig lib/pgxs && \
    tar -cf /postgres.tar .
FROM scratch
COPY --from=build /postgres.tar /
