FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w -buildid=" -o /out/agy-hostd ./cmd/agy-hostd && \
    go build -trimpath -ldflags="-s -w -buildid=" -o /out/agy-host ./cmd/agy-host && \
    go build -trimpath -ldflags="-s -w -buildid=" -o /out/agy-hostctl ./cmd/agy-hostctl && \
    go build -trimpath -ldflags="-s -w -buildid=" -o /out/agy-host-elevated ./cmd/agy-host-elevated

FROM alpine:3.21
WORKDIR /app
COPY --from=build /out/agy-hostd /usr/local/bin/agy-hostd
COPY --from=build /out/agy-host /usr/local/bin/agy-host
COPY --from=build /out/agy-hostctl /usr/local/bin/agy-hostctl
COPY --from=build /out/agy-host-elevated /usr/local/bin/agy-host-elevated
ENTRYPOINT ["agy-hostctl"]
