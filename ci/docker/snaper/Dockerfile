FROM ghcr.io/canonical/snapcraft:8_core22@sha256:f24fc9cd8a1f394b48dcd35f8e3f31b127023a4bb79134afeb2728b012bf2007

ARG DEBIAN_FRONTEND=noninteractive

# NOTE: Don't remove apt sources after installation here because snapcraft needs them.
RUN apt-get update && \
  apt-get install --no-install-recommends -y \
  elfutils \
  git \
  file

ARG SNAPCRAFT_TAG=8.14.5
ARG SNAPCRAFT_SHA=f725c11628cbef30cb1279a917c0c76c615c2640
# Hash checking the tag
RUN git clone --depth=1 --branch ${SNAPCRAFT_TAG} https://github.com/canonical/snapcraft.git /tmp/snapcraft-src \
  && test "$(git -C /tmp/snapcraft-src rev-parse HEAD)" = "$SNAPCRAFT_SHA"
# Put the missing Snapcraft extension assets where the extension expects them
RUN mkdir -p /usr/share/snapcraft/extensions \
 && cp -a /tmp/snapcraft-src/extensions/* /usr/share/snapcraft/extensions/ \
 && rm -rf /tmp/snapcraft-src

# This is a work around craftctl not available in docker
ENV PATH="/usr/libexec/snapcraft:$PATH"

# override the entrypoint from base image, because
# it runs long-running process which we don't need
ENTRYPOINT []
