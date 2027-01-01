# GitHub Webhooks

## Setup

1. Go to repo **Settings → Webhooks → Add webhook**
2. **Payload URL**: `https://deploy.example.com/webhook/my-app`
3. **Content type**: `application/json` (GitHub's default is the form type, which deploq refuses)
4. **Secret**: the value of the variable that your project's `secret` names
5. **Events**: Select `push` and/or `Releases` (matching your `trigger` config)

## Verification

deploq verifies GitHub webhooks using HMAC-SHA256 signature in the `X-Hub-Signature-256` header. Constant-time comparison prevents timing attacks.
