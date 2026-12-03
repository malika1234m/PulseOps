FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /pulseops ./cmd/server

FROM alpine:3.23
RUN adduser -D -H -u 10001 pulseops
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /pulseops /usr/local/bin/pulseops
USER 10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/pulseops"]
