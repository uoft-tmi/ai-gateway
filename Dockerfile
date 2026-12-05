FROM golang:1.26-alpine AS build
ARG CMD=./cmd/gateway
WORKDIR /src
COPY go.mod ./
COPY cmd/ cmd/
COPY internal/ internal/
COPY mockprovider/ mockprovider/
RUN CGO_ENABLED=0 go build -o /out/app "$CMD"

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
ENTRYPOINT ["/app"]
