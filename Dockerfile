FROM alpine

ARG BUILDARCH
WORKDIR /app
RUN apk add --no-cache tzdata
COPY ./${BUILDARCH}/release /app/
# API only: the admin UI bundled in the release archive runs in its own
# container (rustdesk-api-web).
RUN rm -rf /app/resources/admin
VOLUME /app/data

EXPOSE 21114
CMD ["./apimain"]
