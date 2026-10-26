FROM node:24.22.1-trixie-slim
ARG LIGHTPANDA_VERSION=1.0.2
ARG LIGHTPANDA_SHA256_X86_64=ae7d01d261efb9e480e18ce3424533332883863bcf70b12a4321b5733f37e19e
ARG LIGHTPANDA_SHA256_AARCH64=ac546dfc43c533430da92b75ab36f2a29da7d6324d5d38baf606ef2e0d849345

WORKDIR /app/browser-service
RUN apt-get update \
  && apt-get install -y --no-install-recommends ca-certificates curl xvfb fluxbox pulseaudio \
    libgl1 libglx-mesa0 libgl1-mesa-dri libegl1 libgles2 \
    fonts-liberation fonts-dejavu-core fonts-noto-core fonts-noto-cjk fonts-noto-color-emoji fonts-cantarell \
  && curl -fsSLo /tmp/chrome.deb "https://dl.google.com/linux/direct/google-chrome-stable_current_$(dpkg --print-architecture).deb" \
  && apt-get install -y --no-install-recommends /tmp/chrome.deb \
  && arch="$(uname -m)" \
  && if [ "$arch" = aarch64 ]; then sum="$LIGHTPANDA_SHA256_AARCH64"; else sum="$LIGHTPANDA_SHA256_X86_64"; fi \
  && curl -fsSLo /usr/local/bin/lightpanda "https://github.com/lightpanda-io/browser/releases/download/${LIGHTPANDA_VERSION}/lightpanda-${arch}-linux" \
  && echo "$sum  /usr/local/bin/lightpanda" | sha256sum -c - \
  && chmod 0755 /usr/local/bin/lightpanda \
  && rm -rf /tmp/chrome.deb /var/lib/apt/lists/* \
  && mkdir -p /data /home/node/.fluxbox \
  && chown -R node:node /data /home/node
COPY browser-service/package.json browser-service/package-lock.json browser-service/.npmrc browser-service/tsconfig.json ./
RUN npm ci --omit=dev --ignore-scripts
COPY --chown=node:node browser-service/desktop/fluxbox-init /home/node/.fluxbox/init
COPY --chown=node:node browser-service/desktop/fluxbox-apps /home/node/.fluxbox/apps
COPY browser-service/desktop ./desktop
COPY pkg/fetch/signatures.json /app/pkg/fetch/signatures.json
COPY browser-service/src ./src
COPY browser-service/public ./public
COPY browser-service/docker-entrypoint.sh ./
ENV BROWSER_SERVICE_HOST=0.0.0.0 \
    BROWSER_SERVICE_PORT=8090 \
    BROWSER_SERVICE_HEADLESS=false \
    BROWSER_SERVICE_CHANNEL=chrome \
    BROWSER_SERVICE_CHROME_ARGS="--use-gl=angle --use-angle=gl --ignore-gpu-blocklist" \
    BROWSER_SERVICE_DATA_DIR=/data/identities \
    BROWSER_SERVICE_PROFILES_DIR=/data/profiles \
    DISPLAY=:99 \
    LANG=en_US.UTF-8
USER node
VOLUME /data
EXPOSE 8090
ENTRYPOINT ["./docker-entrypoint.sh"]
