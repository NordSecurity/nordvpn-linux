#!/usr/bin/env bash
set -euo pipefail

PUSH_TO_REGISTRY=false
if [ "${1:-}" = "--push" ]; then
	PUSH_TO_REGISTRY=true
	shift
fi

if [ "$#" -ne 4 ]; then
	echo "Usage: $0 [--push] <image name> <version> <platforms> <dockerfile folder>"
	exit 1
fi

IMAGE_NAME=$1
IMAGE_VERSION=$2
PLATFORMS=$3
DOCKERFILE_FOLDER=$4
IMAGE="$IMAGE_NAME:$IMAGE_VERSION"

if [[ "$PLATFORMS" == *,* ]]; then
	# check if multi-platform build is supported
	if docker info -f '{{ .DriverStatus }}' | grep -vq containerd; then
		echo "Enable multi-platform build for docker https://docs.docker.com/build/building/multi-platform/#simple-multi-platform-build-using-emulation and https://docs.docker.com/build/building/multi-platform/#install-qemu-manually"
		exit 1
	fi
fi

if [ "$PUSH_TO_REGISTRY" = true ]; then
	# never overwrite an image that is already in the registry
	if docker buildx imagetools inspect "$IMAGE" >/dev/null 2>&1; then
		echo "$IMAGE already exists in the registry, skipping"
		exit 0
	fi
	OUTPUT=--push
else
	OUTPUT=--load
fi

# the default docker builder cannot build for several platforms at once,
# so we need to use a separate builder that can
# it will be created only on the first run
BUILDER=nordvpn-multiplatform
if ! docker buildx inspect "$BUILDER" >/dev/null 2>&1; then
	docker buildx create --name "$BUILDER" --driver docker-container
fi

echo "Building $IMAGE for $PLATFORMS"
docker buildx build \
	--provenance=false \
	--builder "$BUILDER" \
	--platform "$PLATFORMS" \
	--tag "$IMAGE" \
	"$OUTPUT" \
	"$DOCKERFILE_FOLDER"

if [ "$PUSH_TO_REGISTRY" = true ]; then
	# list the digest of each platform's image
	docker buildx imagetools inspect "$IMAGE"
fi
