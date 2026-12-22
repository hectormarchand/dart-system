FROM golang:1.27.2-alpine3.24 AS build

WORKDIR /build

COPY dart-backend/go.mod dart-backend/go.sum ./

RUN go mod download

COPY . ./

RUN CGO_ENABLED=0 go build -C dart-backend/ -o /app/dart-backend

# distroless has no shell: create the SQLite volume mount point here, owned by nonroot.
RUN mkdir /data

FROM gcr.io/distroless/static-debian13:nonroot

WORKDIR /app

COPY --from=build /app/dart-backend ./
COPY --from=build --chown=nonroot:nonroot /data /data

ENV databasePath=/data/dart.db

CMD ["./dart-backend"]
