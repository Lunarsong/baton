package lint

import (
	"encoding/base64"
	"strings"
)

// A fixture is a string and every match the default rules must find in it,
// by rule and matched text (unmasked), in the order Check returns them. A
// near-miss usually expects no match at all; where it rightly trips another
// rule, that match is listed too, so a fixture also catches a rule that
// fires where it should not.
type fixture struct {
	text string
	want []want
}

type want struct{ rule, text string }

func w(rule, text string) want { return want{rule, text} }

// Shaped as Baton's own secrets are (internal/clock): "bt_", a kind, "_" and
// base32. None was ever issued.
const (
	tokSession   = "bt_s_7K2F9Q4M8N1P3R5T6V0W2X4Y6Z8A1B3C5D7E9G0H2J4K6M8N0P2Q4R"
	tokEnrolment = "bt_e_cr_01J9ZQ3K4M5N6P7Q8R9S0T1V2W_3K4M5N6P7Q8R9S0T1V2W01J9ZQ"
	tokPersonal  = "bt_p_7k2f9q4m8n1p3r5t6v0w2x4y"
	tokShortest  = "bt_m_01J9ZQ3K4M5N6P7Q"
)

// jwt builds a token from its header and payload JSON and a signature.
func jwt(header, payload, sig string) string {
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(header)) + "." + enc.EncodeToString([]byte(payload)) + "." + sig
}

var (
	jwtSigned   = jwt(`{"alg":"HS256","typ":"JWT"}`, `{"sub":"impl-1","ws":"PA"}`, "Zk2LmQ4xR7tW1_9f8-Q2hlY2tvdXQ")
	jwtSpaced   = jwt(`{ "alg": "HS256" }`, `{"sub":"impl-1"}`, "c2lnbmF0dXJl")
	jwtUnsigned = jwt(`{"alg":"none"}`, `{"sub":"impl-1"}`, "")
)

// Published key formats, assembled at test time so that no key-shaped
// literal sits in the source for a code host's secret scanning to find.
// None was ever issued.
var (
	keyCloudID  = "AK" + "IA" + "Q7K2F9M4N8P1R3T5"
	keyCodeHost = "gh" + "p_" + strings.Repeat("a1B2c3", 6)
	keyChat     = "xo" + "xb-" + "1234567890-abcdefghij"
	keyPayment  = "sk" + "_live_" + strings.Repeat("Ab1", 8)
	keyModel    = "sk" + "-ant-" + strings.Repeat("aB3_", 8)
)

// Random strings, as a password, API key or session secret is. Each is
// checked to be secret-like by TestRules itself.
const (
	secretMixed  = "Zx8kP2mQ9rT4vW7yB1nC5dF3gH6jK0lM"         // 32, base64 letters and digits
	secretMixed2 = "q7Rk2Lp9Vx4Mz8Nw3Tb6Yc1Hd5Fg0Js2Ka"       // 34
	secretB64    = "wJ8+Kp2/Lm9Qx4Rt7Vy1Bn5Cd3Fg6Hj0Ks"       // 34, with + and /
	secretLower  = "k3j9x2m8q4w7z1v5n6b0p3r8t2y4u9i1"         // 32, lowercase and digits
	secretUpper  = "7K2F9Q4M8N1P3R5T6V0W2X4Y6Z8A1B3C"         // 32, base32
	secretLong   = "4fK9pL2mQ8rT6vX1zB3nC5dF7gH9jK1lM3pQ5rS7" // 40
)

// ruleFixtures has, for each default rule, strings it must match and
// near-misses it must pass, the near-misses of D1's "Passes" column among
// them (TestD1PassesColumn lists those alone).
var ruleFixtures = map[string]struct{ match, pass []fixture }{
	"home-path": {
		match: []fixture{
			{"Full log at /home/alice/checkout/build.log shows the rounding step.",
				[]want{w("home-path", "/home/alice/checkout/build.log"), w("user-name", "alice")}},
			{"/Users/alice", []want{w("home-path", "/Users/alice"), w("user-name", "alice")}},
			{"see /Users/alice/src/checkout.", []want{w("home-path", "/Users/alice/src/checkout"), w("user-name", "alice")}},
			{`C:\Users\alice\checkout\build.log`, []want{w("home-path", `C:\Users\alice\checkout\build.log`), w("user-name", "alice")}},
			{"c:/users/Alice/checkout", []want{w("home-path", "c:/users/Alice/checkout"), w("user-name", "Alice")}},
			{`C:\Documents and Settings\alice\report.txt`, []want{w("home-path", `C:\Documents and Settings\alice\report.txt`), w("user-name", "alice")}},
			{"/mnt/c/Users/alice/checkout", []want{w("home-path", "/mnt/c/Users/alice/checkout"), w("user-name", "alice")}},
			{"cp ~alice/notes.txt .", []want{w("home-path", "~alice/notes.txt"), w("user-name", "alice")}},
			{"(/home/alice.smith/checkout)", []want{w("home-path", "/home/alice.smith/checkout"), w("user-name", "alice.smith")}},
			{"/home/josé/checkout", []want{w("home-path", "/home/josé/checkout"), w("user-name", "josé")}},
			{"PATH=/home/alice/bin:/usr/bin", []want{w("home-path", "/home/alice/bin"), w("user-name", "alice"), w("abs-path", "/usr/bin")}},
			{"/home/alice/checkout/main.go:42:7: undefined", []want{w("home-path", "/home/alice/checkout/main.go"), w("user-name", "alice")}},
			{`{"path":"\/home\/alice\/checkout\/build.log"}`,
				[]want{w("home-path", `\/home\/alice\/checkout\/build.log`), w("user-name", "alice")}},
			{`{"path":"C:\\Users\\alice\\checkout"}`, []want{w("home-path", `C:\\Users\\alice\\checkout`), w("user-name", "alice")}},
		},
		pass: []fixture{
			{"~/", nil},
			{"Logs are in ~/checkout/build.log", nil},
			{"$HOME/checkout/build.log", nil},
			{"%USERPROFILE%\\checkout", nil},
			{"checkout/build.log", nil},
			{"the /home/ directory", nil},
			{"/home/$USER/checkout", nil},
			{"/home/<user>/checkout", nil},
			{"src/home/alice/notes.md", nil},
			{"https://example.com/home/alice", nil},
			{"https://example.com/~alice/", nil},
			{"https://app.example.com/#/home/alice", nil},
			{"GET /users/alice", nil},
			{"the build takes ~5 minutes", nil},
			{"about ~ten minutes", nil},
			{"the short name PROGRA~1 stays", nil},
		},
	},
	"abs-path": {
		match: []fixture{
			{"wrote /tmp/checkout-42/build.log", []want{w("abs-path", "/tmp/checkout-42/build.log")}},
			{"config in /etc/checkout/app.yaml.", []want{w("abs-path", "/etc/checkout/app.yaml")}},
			{"/var/folders/xy/abc123/T/checkout.sock", []want{w("abs-path", "/var/folders/xy/abc123/T/checkout.sock")}},
			{"/private/tmp/checkout.log", []want{w("abs-path", "/private/tmp/checkout.log")}},
			{"/opt/checkout/bin/run", []want{w("abs-path", "/opt/checkout/bin/run")}},
			{"/Volumes/Backup/checkout.tar", []want{w("abs-path", "/Volumes/Backup/checkout.tar")}},
			{"/Applications/Checkout.app/Contents", []want{w("abs-path", "/Applications/Checkout.app/Contents")}},
			{"/mnt/data/checkout", []want{w("abs-path", "/mnt/data/checkout")}},
			{"/media/usb/checkout.zip", []want{w("abs-path", "/media/usb/checkout.zip")}},
			{"/root/.ssh/config", []want{w("abs-path", "/root/.ssh/config")}},
			{`D:\work\checkout\build.log`, []want{w("abs-path", `D:\work\checkout\build.log`)}},
			{"C:/work/checkout", []want{w("abs-path", "C:/work/checkout")}},
			{`\\fileserver\share\checkout\build.log`, []want{w("abs-path", `\\fileserver\share\checkout\build.log`)}},
			{`"\/var\/log\/checkout.log"`, []want{w("abs-path", `\/var\/log\/checkout.log`)}},
			{`"D:\\work\\checkout"`, []want{w("abs-path", `D:\\work\\checkout`)}},
			{`"\\\\fileserver\\share\\checkout"`, []want{w("abs-path", `\\\\fileserver\\share\\checkout`)}},
			{"--config=/etc/checkout.conf", []want{w("abs-path", "/etc/checkout.conf")}},
			{"server:/srv/checkout.git", []want{w("abs-path", "/srv/checkout.git")}},
			{"[log](/tmp/checkout.log)", []want{w("abs-path", "/tmp/checkout.log")}},
			{"make 2>/tmp/err.log", []want{w("abs-path", "/tmp/err.log")}},
			{"#!/usr/bin/python3", []want{w("abs-path", "/usr/bin/python3")}},
		},
		pass: []fixture{
			{"GET /v1/sessions", nil},
			{"POST /v1/workspaces/PA/tickets", nil},
			{"https://example.com/etc/hosts", nil},
			{"http://localhost:8080/var/checkout", nil},
			{"ftp://files.example.com/tmp/checkout.tar", nil},
			{"//cdn.example.com/lib/checkout.js", nil},
			{"checkout/etc/config.yaml", nil},
			{"./usr/lib/checkout", nil},
			{"../var/log/checkout.log", nil},
			{"make 2>/dev/null", nil},
			{"#!/usr/bin/env bash", nil},
			{"#!/bin/sh", nil},
			{"read from /dev/stdin, write to /dev/stdout", nil},
			{"exec 3>/dev/fd/3", nil},
			{"files in /tmp are cleared", nil},
			{"edit /etc and restart", nil},
			{"/library/books and /system/health", nil},
			{"http://example.com and https://example.com", nil},
		},
	},
	"file-url": {
		match: []fixture{
			{"open file:///home/alice/checkout/report.html", []want{w("file-url", "file:///home/alice/checkout/report.html")}},
			{"FILE:///C:/work/checkout.txt", []want{w("abs-path", "C:/work/checkout.txt"), w("file-url", "FILE:///C:/work/checkout.txt")}},
			{"file://fileserver/share/checkout.log", []want{w("file-url", "file://fileserver/share/checkout.log")}},
			{`"file:\/\/\/tmp\/checkout.log"`, []want{w("file-url", `file:\/\/\/tmp\/checkout.log`)}},
			{"(file:/etc/checkout.conf)", []want{w("file-url", "file:/etc/checkout.conf"), w("abs-path", "/etc/checkout.conf")}},
		},
		pass: []fixture{
			{"https://example.com/report.html", nil},
			{"the file:// scheme", nil},
			{"file: see below", nil},
			{"profile:/checkout", nil},
			{"my-file:/checkout", nil},
			{"Filename: report.html", nil},
		},
	},
	"user-name": {
		match: []fixture{
			{"alice@build-box:~/checkout$ make test", []want{w("user-name", "alice")}},
			{"root@box-a:/srv/checkout# ls", []want{w("user-name", "root"), w("abs-path", "/srv/checkout")}},
			{"[alice@box-a checkout]$ make", []want{w("user-name", "alice")}},
			{"alice@box-a ~ % make", []want{w("user-name", "alice")}},
			{"bob@box-b$ ls", []want{w("user-name", "bob")}},
			{"cat ~bob/notes.txt", []want{w("home-path", "~bob/notes.txt"), w("user-name", "bob")}},
			{`{"line":"alice@box-a:~$ make"}`, []want{w("user-name", "alice")}},
			{`ok\nalice@box-a:~$ make`, []want{w("user-name", "alice")}},
		},
		pass: []fixture{
			{"alice reviewed the change", nil},
			{"ask alice@box-a", nil},
			{"checkout-sdk@4.2.10", nil},
			{"installed checkout-sdk@4.2.10: ok", nil},
			{"@scope/checkout@1.2.3", nil},
			{"checkout@latest", nil},
			{"checkout@latest: ok", nil},
			{"git@code.team-a.net:team/checkout.git", nil},
		},
	},
	"email": {
		match: []fixture{
			{"Contact alice@team-a.net about the discount code.", []want{w("email", "alice@team-a.net")}},
			{"Co-authored-by: Alice <alice.smith+checkout@mail.team-a.net>", []want{w("email", "alice.smith+checkout@mail.team-a.net")}},
			{"mailto:bob@team-a.org", []want{w("email", "bob@team-a.org")}},
			{"ALICE@TEAM-A.NET", []want{w("email", "ALICE@TEAM-A.NET")}},
			{"josé@équipe-a.fr", []want{w("email", "josé@équipe-a.fr")}},
			{"send to alice@team-a.net.", []want{w("email", "alice@team-a.net")}},
			{"alice@team-a.net: please review", []want{w("email", "alice@team-a.net")}},
		},
		pass: []fixture{
			{"alice@example.com", nil},
			{"bob@checkout.example.org", nil},
			{"noreply@example.net", nil},
			{"ci@build.test", nil},
			{"alice@team-a.invalid", nil},
			{"alice@localhost and alice@box.localhost", nil},
			{"checkout-sdk@4.2.10", nil},
			{"checkout-sdk@4.2.10-beta", nil},
			{"logo@2x.png and icon@1.5x.png", nil},
			{"https://alice@code.team-a.net/team/checkout", nil},
			{"git@code.team-a.net:team/checkout.git", nil},
			{"alice@box-a", nil},
		},
	},
	"url-credentials": {
		match: []fixture{
			{"postgres://app:s3cr3t-Pa55@db.team-a.net:5432/checkout", []want{w("url-credentials", "postgres://app:s3cr3t-Pa55")}},
			{"redis://:hunter2hunter2@cache:6379/0", []want{w("url-credentials", "redis://:hunter2hunter2")}},
			{"https://alice:Xy9-pQ2w@code.team-a.net/team/checkout.git", []want{w("url-credentials", "https://alice:Xy9-pQ2w")}},
			{"HTTPS://deploy:tok3n@ci.team-a.net", []want{w("url-credentials", "HTTPS://deploy:tok3n")}},
		},
		pass: []fixture{
			{"https://example.com:8080/checkout", nil},
			{"https://alice@code.team-a.net/checkout", nil},
			{"postgres://app:${DB_PASSWORD}@db:5432/checkout", nil},
			{"postgres://app:$PGPASSWORD@db/checkout", nil},
			{"redis://:<password>@cache:6379", nil},
			{"https://alice:****@code.team-a.net/", nil},
			{"postgres://app:@db/checkout", nil},
		},
	},
	"auth-header": {
		match: []fixture{
			{"Authorization: Bearer 9f8Zk2LmQ4xR7tW1", []want{w("auth-header", "Authorization: Bearer 9f8Zk2LmQ4xR7tW1")}},
			{"authorization: basic YWxpY2U6czNjcjN0UGE1NQ==", []want{w("auth-header", "authorization: basic YWxpY2U6czNjcjN0UGE1NQ==")}},
			{`{"Authorization": "Token Zx81kLm0Pq2v"}`, []want{w("auth-header", `Authorization": "Token Zx81kLm0Pq2v`)}},
			{`curl -H 'Proxy-Authorization: Basic YWxpY2U6czNjcjN0' https://example.com`, []want{w("auth-header", "Proxy-Authorization: Basic YWxpY2U6czNjcjN0")}},
			{`req.Header.Set("Authorization", "Bearer 9f8Zk2LmQ4xR7tW1")`, []want{w("auth-header", `Authorization", "Bearer 9f8Zk2LmQ4xR7tW1`)}},
			{"Cookie: sid=Q2hlY2tvdXQtc2Vzc2lvbi0xMjM0NQ; theme=dark", []want{w("auth-header", "Cookie: sid=Q2hlY2tvdXQtc2Vzc2lvbi0xMjM0NQ; theme=dark")}},
			{"Set-Cookie: session=4fK9pL2mQ8rT6vX1zB3n; Path=/; HttpOnly", []want{w("auth-header", "Set-Cookie: session=4fK9pL2mQ8rT6vX1zB3n; Path=/; HttpOnly")}},
		},
		pass: []fixture{
			{"Authorization:", nil},
			{"Send the Authorization header.", nil},
			{"Authorization: Bearer <token>", nil},
			{"Authorization: Bearer $CHECKOUT_TOKEN", nil},
			{"Authorization: Bearer ${API_TOKEN}", nil},
			{"Authorization: Bearer followed by the token", nil},
			{"Authorization: Bearer your-token-here", nil},
			{"Authorization: Bearer XXXXXXXXXXXXXXXX", nil},
			{"Authorization: Basic ................", nil},
			{"Cookie: sid=XXXXXXXXXXXXXXXXXXXXXXXX", nil},
			{"Authorization: Basic abc", nil},
			{"Cookie: theme=dark", nil},
			{"Set-Cookie: lang=en; Path=/; Expires=Wed, 21 Oct 2026 07:28:00 GMT", nil},
			{"Cookie:", nil},
			{"the session cookie expires", nil},
		},
	},
	"token-baton": {
		match: []fixture{
			{"export BATON_TOKEN=" + tokSession, []want{w("token-baton", tokSession)}},
			{"baton enroll --code " + tokEnrolment, []want{w("token-baton", tokEnrolment)}},
			{"http://127.0.0.1:8080/setup#" + tokSession, []want{w("token-baton", tokSession)}},
			{tokPersonal, []want{w("token-baton", tokPersonal)}},
			{"(" + tokShortest + ")", []want{w("token-baton", tokShortest)}},
		},
		pass: []fixture{
			{"Tokens start with bt_ and a kind letter.", nil},
			{"a bt_s_ token", nil},
			{"session token bt_s_…7K2F", nil},
			{"bt_p_<token>", nil},
			{"bt_db_connection_settings_value", nil},
			{"abt_s_7K2F9Q4M8N1P3R5T6V0W", nil},
			{"bt_s_7K2F9Q4M8N1P3R5", nil},
			{"BT_SESSION_TOKEN_FILE", nil},
		},
	},
	"private-key": {
		match: []fixture{
			{"-----BEGIN RSA PRIVATE KEY-----\nMIIE…", []want{w("private-key", "-----BEGIN RSA PRIVATE KEY-----")}},
			{"-----BEGIN OPENSSH PRIVATE KEY-----", []want{w("private-key", "-----BEGIN OPENSSH PRIVATE KEY-----")}},
			{"-----BEGIN PRIVATE KEY-----", []want{w("private-key", "-----BEGIN PRIVATE KEY-----")}},
			{"-----BEGIN ENCRYPTED PRIVATE KEY-----", []want{w("private-key", "-----BEGIN ENCRYPTED PRIVATE KEY-----")}},
			{"-----BEGIN EC PRIVATE KEY-----", []want{w("private-key", "-----BEGIN EC PRIVATE KEY-----")}},
			{"-----BEGIN PGP PRIVATE KEY BLOCK-----", []want{w("private-key", "-----BEGIN PGP PRIVATE KEY BLOCK-----")}},
			{`{"key":"-----BEGIN PRIVATE KEY-----\nMIIB…"}`, []want{w("private-key", "-----BEGIN PRIVATE KEY-----")}},
		},
		pass: []fixture{
			{"-----BEGIN PUBLIC KEY-----", nil},
			{"-----BEGIN RSA PUBLIC KEY-----", nil},
			{"-----BEGIN CERTIFICATE-----", nil},
			{"-----BEGIN PGP PUBLIC KEY BLOCK-----", nil},
			{"Never paste a private key.", nil},
			{"BEGIN PRIVATE KEY", nil},
			{"-----END PRIVATE KEY-----", nil},
		},
	},
	"jwt": {
		match: []fixture{
			{"the token was " + jwtSigned + " until it expired", []want{w("jwt", jwtSigned)}},
			{jwtSpaced, []want{w("jwt", jwtSpaced)}},
			{"unsigned: " + jwtUnsigned, []want{w("jwt", jwtUnsigned)}},
		},
		pass: []fixture{
			{"eyJhbGciOi", nil},
			{"version 1.2.3", nil},
			{"abcdefghijk.lmnop.qrstu", nil},
			{"checkout.team-a.net", nil},
			{"eyJub3QganNvbg.e30.c2ln", nil},
		},
	},
	"known-key-prefix": {
		match: []fixture{
			{"export AWS_KEY_ID=" + keyCloudID, []want{w("known-key-prefix", keyCloudID)}},
			{"push with " + keyCodeHost + " then", []want{w("known-key-prefix", keyCodeHost)}},
			{"chat: " + keyChat, []want{w("known-key-prefix", keyChat)}},
			{"(" + keyPayment + ")", []want{w("known-key-prefix", keyPayment)}},
			{"model " + keyModel, []want{w("known-key-prefix", keyModel)}},
		},
		pass: []fixture{
			{"AKIA alone, and ASIA in prose", nil},
			{"a token starting ghp_ goes in the vault", nil},
			{"live keys start sk_live_ and test keys sk_test_", nil},
			{"xoxb- is the bot prefix", nil},
			{"X" + keyCloudID, nil},
		},
	},
	"secret-entropy": {
		match: []fixture{
			{`api_key = "` + secretMixed + `"`, []want{w("secret-entropy", secretMixed)}},
			{"SESSION_SECRET=" + secretMixed2, []want{w("secret-entropy", secretMixed2)}},
			{"password: " + secretLong, []want{w("secret-entropy", secretLong)}},
			{secretMixed + " is the signing key", []want{w("secret-entropy", secretMixed)}},
			{"credential: " + secretLower, []want{w("secret-entropy", secretLower)}},
			{"secret: " + secretB64, []want{w("secret-entropy", secretB64)}},
			{"AUTH " + secretUpper, []want{w("secret-entropy", secretUpper)}},
			{"token" + strings.Repeat(" ", 20) + secretMixed, []want{w("secret-entropy", secretMixed)}},
		},
		pass: []fixture{
			{"signing key fingerprint 3f9a2c4e8b1d7f6a5c3e9b2d4f8a1c6e7b9d3f5a", nil},
			{"session 550e8400-e29b-41d4-a716-446655440000", nil},
			{"session s_01J9ZQ3K4M5N6P7Q8R9S0T1V2W", nil},
			{"token=Zx8kP2mQ9rT4vW7y", nil},
			{"token" + strings.Repeat(" ", 21) + secretMixed, nil},
			{"The checksum " + secretMixed + " was printed.", nil},
			{"Fixed the session refresh in internal/auth/session_v2/token_store_test.go", nil},
			{"SessionTokenRefreshIntervalMilliseconds2 is the auth setting", nil},
			{"TestRevokeConnectionEndsSessionsAndPolls2 covers the session", nil},
			{"--session-token-refresh-interval-ms-v2-default", nil},
			{"token: oauth2_client_credentials_grant_type_v2", nil},
			{"key: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa1111", nil},
			{"session ZxkPmQrTvWyBnCdFgHjKlMqwErtYuIoPas", nil},
		},
	},
}

// d1Passes is appendix D1's "Passes" column, entry by entry, as text each
// rule must pass. jwt's column says "None".
var d1Passes = map[string][]string{
	"home-path":       {"~/", "$HOME", "checkout/build.log"},
	"abs-path":        {"/v1/sessions", "https://example.com/v1/sessions/checkout"},
	"file-url":        {"https://example.com/checkout/report.html"},
	"user-name":       {"alice", "name@1.2.3", "@scope/name@1.2.3", "name@latest"},
	"email":           {"alice@example.com", "checkout-sdk@4.2.10"},
	"url-credentials": {"https://alice@code.team-a.net/checkout"},
	"auth-header":     {"Authorization", "Cookie", "Set-Cookie", "Authorization:", "Cookie:"},
	"token-baton":     {"bt_", "Session tokens start with bt_s_ and personal tokens with bt_p_."},
	"private-key": {
		"-----BEGIN PUBLIC KEY-----", "-----BEGIN CERTIFICATE-----",
	},
	"secret-entropy": {
		"session abc1234",                                        // a revision shorter than 32
		"token 3f9a2c4e8b1d7f6a5c3e9b2d4f8a1c6e",                 // a hash shorter than 32
		"session cr_01J9ZQ3K4M5N6P7Q8R9S0T1V2W",                  // an id shorter than 32
		"The value " + secretMixed + " came from the generator.", // no such word nearby
	},
}
