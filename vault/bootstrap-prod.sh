#!/bin/sh
set -eu

for name in smtp_username smtp_password; do
	if [ -f "/run/secrets/$name" ]; then
		cp "/run/secrets/$name" "/run/smtp-secrets/$name"
		chown 1000:1000 "/run/smtp-secrets/$name"
		chmod 0600 "/run/smtp-secrets/$name"
	fi
done
chown 1000:1000 /run/smtp-secrets
chmod 0700 /run/smtp-secrets
exec su-exec 1000:1000 bash /usr/local/bin/bootstrap.sh
