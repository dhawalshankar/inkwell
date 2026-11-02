# Placeholder app: a static page on port 8080, running as a non-root user.
# Replace with the real thing. The host is arm64, so base images need arm64 builds.
FROM nginxinc/nginx-unprivileged:1.31-alpine@sha256:b5047b9b76845eac124358373c6852377c52e4b05834a47647e955dd91cb8f1e
COPY index.html /usr/share/nginx/html/index.html
