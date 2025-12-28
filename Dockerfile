ARG VERSION_GOLANG=1.23
ARG VERSION_ALPINE=3.22

FROM golang:${VERSION_GOLANG}-alpine${VERSION_ALPINE} AS build

COPY . /project
WORKDIR /project

RUN apk add --no-cache build-base

RUN go build -o prometheus-google-environment ./cmd

FROM alpine:${VERSION_ALPINE}

COPY --from=build /project/prometheus-google-environment /usr/local/bin

EXPOSE 80

ENTRYPOINT ["prometheus-google-environment"]
