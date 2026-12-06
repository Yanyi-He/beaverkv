FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/server ./cmd/client ./cmd/operator
RUN mkdir -p /runtime/data

FROM scratch
LABEL org.opencontainers.image.title="BeaverKV" \
      org.opencontainers.image.source="https://github.com/Yanyi-He/beaverkv"
COPY --from=build /out/server /usr/local/bin/beaverkv-server
COPY --from=build /out/client /usr/local/bin/beaverkv-client
COPY --from=build /out/operator /usr/local/bin/beaverkv-operator
COPY --from=build --chown=65532:65532 /runtime/data/ /data/
USER 65532:65532
EXPOSE 7070 9090
ENTRYPOINT ["/usr/local/bin/beaverkv-server"]
CMD ["-config", "/etc/beaverkv/node.json"]
