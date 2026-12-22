# Security

## Reporting a problem

Please don't report security problems in public issues.

Use GitHub's private reporting instead: go to the
[Security tab](https://github.com/free-kittens/terraform-provider-njalla/security)
and choose **Report a vulnerability**. Only the maintainer sees the report.

Say what the problem is, how to reproduce it and which versions are affected.
You'll get an answer within a week. Once a fix is released, the advisory is
published and you're credited unless you'd rather not be.

## Supported versions

Only the latest release gets security fixes.

## Your API token

The provider never logs your token, and the documentation recommends the
`NJALLA_API_TOKEN` environment variable over writing it in your code. Njalla
lets you limit a token to some domains, record types, methods and IP
addresses: give it no more than your configuration needs.

If you think a token has leaked, remove it in the Njalla panel and create a
new one.
