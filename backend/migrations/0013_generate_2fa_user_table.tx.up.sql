SET statement_timeout
= 0;
CREATE TABLE user_2fa (
    user_id uuid NOT NULL,
    email_enabled boolean NOT NULL DEFAULT false,
    totp_enabled boolean NOT NULL DEFAULT false,
    totp_secret varchar,
    web_authn_enabled boolean NOT NULL DEFAULT false,
    PRIMARY KEY (user_id)
);
