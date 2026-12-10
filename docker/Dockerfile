# MiSalaTV in a container: the release's own Linux binary and nothing else
# (no shell, no package manager). docker/context.sh lays out the build
# context: the binaries, CA certificates and the time zones.
#
#   docker run -d --name misalatv --network host -v misalatv:/config \
#     -e TZ=America/Mexico_City ghcr.io/ali3nated0/misalatv
#
# --network host: MiSalaTV finds the TVs on your network (SSDP, ADB) and
# reaches Plex, Jellyfin, Emby and Kodi there. The dashboard is on :7791;
# let the first phone or laptop in with `docker exec misalatv misalatv allow`.
FROM scratch
ARG TARGETARCH
COPY rootfs/ /
COPY --chown=65532:65532 dirs/ /
COPY bin/misalatv-${TARGETARCH} /usr/bin/misalatv
# MISALATV_LISTEN: where the dashboard listens (the server and `allow` read it)
ENV XDG_CONFIG_HOME=/config HOME=/config TMPDIR=/tmp MISALATV_LISTEN=0.0.0.0:7791
USER 65532:65532
VOLUME /config
EXPOSE 7791
ENTRYPOINT ["/usr/bin/misalatv"]
CMD ["server"]
LABEL org.opencontainers.image.source="https://github.com/ALi3naTEd0/misalatv" \
      org.opencontainers.image.description="MiSalaTV: your TV's watch history, at home" \
      org.opencontainers.image.licenses="MIT"
