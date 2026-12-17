FROM debian:bookworm-slim

# Real plugin frameworks for the e2e S15/S16 scenarios, pinned so runs are
# reproducible and need no network once the image is built. Tests copy what a
# scenario needs into an isolated HOME; nothing here is modified at test time.
#
#   zinit         current release line (includes b980cad, `zinit light` stays in light mode)
#   zinit-v3.17.1 last release before b980cad, where classic `zinit light` runs in load mode
#   legacy        zthxxx/zsh-history-enquirer v1.3.2, the plugin tree existing users still have
ARG OMZ_REF=00c141115932577ef6b619e18e9238bf3ffdb283
ARG ZINIT_REF=839aa17dd2d2c45e0af4b377d9a70de29e63b499
ARG ZINIT_OLD_REF=v3.17.1
ARG ANTIGEN_REF=235311dbd282bd18dce1e965b3e9ffb13af04da2
ARG ZSH_COMPLETIONS_REF=496e684ffa1bc6bb7f89aada79943a40f10b2a00
ARG ZSH_AUTOSUGGESTIONS_REF=85919cd1ffa7d2d5412f6d3fe437ebdbeeec4fc5
ARG FSH_REF=4672ad5dd9ad68a7effc1476d65afb7c584ce2b3
ARG LEGACY_REF=v1.3.2

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        git \
        locales \
        ncurses-base \
        ncurses-term \
        strace \
        zsh \
    && sed -i 's/^# *en_US\.UTF-8 UTF-8/en_US.UTF-8 UTF-8/' /etc/locale.gen \
    && locale-gen \
    && rm -rf /var/lib/apt/lists/* \
    && useradd -m -s /bin/zsh tester \
    && mkdir -p /e2e/artifacts \
    && chown -R tester:tester /e2e

RUN set -eu; \
    fetch() { \
      for attempt in 1 2 3 4 5; do \
        rm -rf "$2" && git init -q "$2" \
          && git -C "$2" fetch -q --depth 1 "https://github.com/$1.git" "$3" \
          && git -C "$2" -c advice.detachedHead=false checkout -q FETCH_HEAD && return 0; \
        sleep $((attempt * 3)); \
      done; \
      echo "fetch $1@$3 failed" >&2; return 1; \
    }; \
    F=/opt/zsh-frameworks; \
    fetch ohmyzsh/ohmyzsh "$F/oh-my-zsh" "$OMZ_REF"; \
    fetch zdharma-continuum/zinit "$F/zinit" "$ZINIT_REF"; \
    fetch zdharma-continuum/zinit "$F/zinit-v3.17.1" "$ZINIT_OLD_REF"; \
    fetch zsh-users/antigen "$F/antigen-repo" "$ANTIGEN_REF"; \
    cp "$F/antigen-repo/bin/antigen.zsh" "$F/antigen.zsh" && rm -rf "$F/antigen-repo"; \
    fetch zsh-users/zsh-completions "$F/plugins/zsh-users---zsh-completions" "$ZSH_COMPLETIONS_REF"; \
    fetch zsh-users/zsh-autosuggestions "$F/plugins/zsh-users---zsh-autosuggestions" "$ZSH_AUTOSUGGESTIONS_REF"; \
    fetch zdharma-continuum/fast-syntax-highlighting "$F/plugins/zdharma-continuum---fast-syntax-highlighting" "$FSH_REF"; \
    fetch zthxxx/zshireki "$F/legacy/zsh-history-enquirer" "$LEGACY_REF"; \
    test -f "$F/legacy/zsh-history-enquirer/zsh-history-enquirer.plugin.zsh"; \
    chmod -R a+rX,go-w "$F"

ENV LANG=C.UTF-8 \
    LC_ALL=C.UTF-8 \
    TERM=xterm-256color \
    E2E_FRAMEWORKS_DIR=/opt/zsh-frameworks

WORKDIR /home/tester
USER tester
