# syntax=docker/dockerfile:1

# Build a static binary. The migrations are embedded in it, so the image
# needs nothing else: /app/api serves, /app/api migrate migrates.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# Distroless: no shell or package manager to exploit, CA certificates for
# calling Xendit over HTTPS, and a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /app/api
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/api"]
CMD ["serve"]
