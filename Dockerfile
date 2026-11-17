FROM alpine:3.21
RUN apk add --no-cache ca-certificates \
    && adduser -D -H -u 65532 -s /sbin/nologin q05
COPY q05-server.bin /q05-server
COPY bigdatasettings /app/bigdatasettings
RUN chmod 755 /q05-server
USER q05
WORKDIR /app
ENTRYPOINT ["/q05-server"]
