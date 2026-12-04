FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_ENABLED=0
RUN go build ./...

FROM alpine:3.21
WORKDIR /app
COPY --from=build /src/agy-hostctl /usr/local/bin/agy-hostctl
ENTRYPOINT ["agy-hostctl"]
