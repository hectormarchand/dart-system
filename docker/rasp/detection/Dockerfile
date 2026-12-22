# Debian trixie ships OpenCV 4.10, the version gocv v0.39.0 targets (see dart-detection/go.mod).
FROM golang:1.27.2-trixie AS build

RUN apt-get update \
    && apt-get install -y --no-install-recommends libopencv-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /build

COPY dart-detection/go.mod dart-detection/go.sum ./

RUN go mod download

COPY dart-detection/ ./

RUN go build -o /app/dart-detection .

# Keep only the shared libraries the binary links (OpenCV and its deps), not the whole dev stack;
# glibc itself comes with the distroless cc runtime image.
RUN mkdir /app/lib \
    && ldd /app/dart-detection | awk '/=> \// { print $3 }' \
    | grep -vE '/(libc|libm|libdl|libpthread|librt|ld-linux[^/]*)\.so' \
    | xargs -I{} cp -L {} /app/lib/

# distroless cc: glibc only, no shell; debian13 = trixie, the glibc the binary was built against.
FROM gcr.io/distroless/cc-debian13:nonroot

WORKDIR /app

COPY --from=build /app ./

ENV LD_LIBRARY_PATH=/app/lib

CMD ["./dart-detection"]
