FROM python:3.12-slim
RUN apt-get update && apt-get install -y --no-install-recommends git && rm -rf /var/lib/apt/lists/*
COPY takumi /usr/local/bin/takumi
LABEL org.takumi.runner="offline"
ENV HOME=/tmp
