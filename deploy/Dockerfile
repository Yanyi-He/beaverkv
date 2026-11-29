FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/server ./cmd/client

FROM scratch
LABEL org.opencontainers.image.title="BeaverKV" \
      org.opencontainers.image.source="https://github.com/Yanyi-He/beaverkv"
COPY --from=build /out/server /usr/local/bin/beaverkv-server
COPY --from=build /out/client /usr/local/bin/beaverkv-client
USER 65532:65532
EXPOSE 7070
ENTRYPOINT ["/usr/local/bin/beaverkv-server"]
CMD ["-mode=standalone", "-listen=0.0.0.0:7070"]
