# syntax=docker/dockerfile:1
ARG GO_VERSION=1.27

FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
# Un solo binario (cmd/simulator) que sirve el cotizador, la pasarela y el emisor legado
# en el puerto 8081; quoter/, psp/ y legacy-issuer/ son paquetes internos.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/simulator ./cmd/simulator

FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/simulator /simulator
EXPOSE 8081
USER nonroot:nonroot
ENTRYPOINT ["/simulator"]
