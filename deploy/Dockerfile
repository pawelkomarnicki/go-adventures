FROM alpine:3.22
RUN addgroup -g 10001 adventure && adduser -D -H -u 10001 -G adventure adventure
COPY --chmod=755 go-adventures /usr/local/bin/go-adventures
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/go-adventures"]
