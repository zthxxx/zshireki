FROM alpine:3

RUN apk add --no-cache \
        ca-certificates \
        ncurses-terminfo \
        ncurses-terminfo-base \
        zsh \
    && adduser -D -s /bin/zsh tester \
    && mkdir -p /e2e/artifacts \
    && chown -R tester:tester /e2e

# OpenWrt-style login profile, so every login-shell session runs against a
# system profile that prints a banner and resets HOME, PATH and HISTFILE.
# Alpine's /etc/zsh/zprofile sources /etc/profile, which resets PATH and runs
# /etc/profile.d/*.sh. The lines mirror openwrt/openwrt@586a93f
# package/base-files/files/etc/profile (banner, HOME from /etc/passwd) and
# package/utils/busybox/files/busybox-history-file.sh (HISTFILE).
# The image tag hashes only this Dockerfile, so the script is written inline.
RUN printf '%s\n' \
        '[ -f /etc/banner ] && cat /etc/banner' \
        'HOME=$(grep -E "^${USER:-root}:" /etc/passwd | cut -d ":" -f 6)' \
        'HOME=${HOME:-/root}' \
        'export HOME' \
        'export HISTFILE=/tmp/.busybox_ash_history' \
        > /etc/profile.d/zz-openwrt-login.sh \
    && printf '%s\n' ' OPENWRT-STYLE LOGIN BANNER (e2e)' > /etc/banner \
    && chmod 644 /etc/profile.d/zz-openwrt-login.sh /etc/banner

ENV LANG=C.UTF-8 \
    LC_ALL=C.UTF-8 \
    TERM=xterm-256color

WORKDIR /home/tester
USER tester
