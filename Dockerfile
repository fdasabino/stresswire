# The build context is prepared by scripts/release.py. Supply the official
# distroless static-debian13:nonroot image as an immutable digest reference.
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
COPY --chown=65532:65532 --chmod=0555 linux-${TARGETARCH}/stresswire /usr/local/bin/stresswire
COPY linux-${TARGETARCH}/LICENSE linux-${TARGETARCH}/BUILDINFO.json linux-${TARGETARCH}/BROWSER-NOTICES.md linux-${TARGETARCH}/sbom.spdx.json /usr/share/doc/stresswire/
COPY linux-${TARGETARCH}/notices/ /usr/share/doc/stresswire/notices/
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/stresswire"]
CMD ["--help"]
