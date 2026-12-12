# OpenFirewall

Two independent, single-shot CLIs that keep a cloud firewall rule aligned with
the machine's **current public IP**, so a tunnel from a home machine with a
dynamic IP survives ISP IP changes. One CLI per cloud vendor:

| Binary | Cloud & product | API semantics |
|---|---|---|
| `open-firewall-tencent-lighthouse` | Tencent Cloud **Lighthouse** (`lhins-…` instances) | `DescribeFirewallRules` + `ModifyFirewallRules` — atomic full-ruleset replace |
| `open-firewall-aliyun-ecs` | Alibaba Cloud **ECS** security groups (`sg-…`) | `DescribeSecurityGroupAttribute` / `AuthorizeSecurityGroup` / `RevokeSecurityGroup` / `ModifySecurityGroupRule` — incremental diff |

> Product targeting note: the Alibaba variant deliberately targets **ECS**,
> *not* Alibaba's lightweight Lighthouse-equivalent product (轻量应用服务器 /
> SWAS) — on Alibaba Cloud, ECS is the more cost-effective choice, and its
> security-group API surface is what this tool speaks. The Tencent variant
> targets Tencent **Lighthouse**, whose firewall API differs from Tencent CVM
> security groups. Do not mix the two families up.

**This project is written by AI under human review**; commits are authored
as `ai-flaregitee`.

## Prerequisites

* Go 1.24+ to build (or a prebuilt static binary — see Build).
* A cloud-side target: a Tencent Lighthouse instance (`instanceId`) or an
  Alibaba Cloud ECS security group (`securityGroupId`), plus a working
  credential for that vendor (see Credential management).
* An `ipCommand` that prints exactly one public IP (IPv4 or IPv6) to stdout.

## Behavior contract (both tools)

* **Single-shot**: one invocation = one "resolve IP → fetch rules → plan →
  apply if needed" cycle. Scheduling/looping belongs to the outer watchdog
  (e.g. a ping-driven systemd service); these tools deliberately contain no
  loop.
* **Exit codes**: `0` on success (including the no-op case), `1` on any
  failure (config missing/invalid, IP command failure, API failure).
* **Public IP** comes from the configured `ipCommand`: a subprocess, executed
  WITHOUT a shell (argv split on whitespace — pass a single executable path),
  stderr merged into stdout, 10 s timeout, must exit 0 with non-blank output.
  The output is *not* validated as an IP; emit exactly one bare IP.
* **Marker identity**: the tool owns rules whose `description == ruleName`.
  A stateless single-shot tool cannot persist a server rule id across runs,
  so the description marker is its stateless handle; every update drops all
  stale marker rules and keeps exactly one holding the current IP.
* **No-op rule**: if ANY existing rule (of the matching IP family) already
  equals the current IP, nothing is written ("No firewall update needed.").
* **IP family** is detected from the IP itself (contains `:` ⇒ IPv6). The
  marker rule always holds only the most recent IP of whichever family was
  last seen.

### Tencent (Lighthouse) specifics

* Config: `instanceId`, `ruleName`, `ipCommand`, `region` (default
  `ap-beijing`).
* Rule encoding: `protocol=ALL`, `port=ALL`, `action=ACCEPT`, CIDR written
  bare (e.g. `203.0.113.7`).
* Update = `ModifyFirewallRules` with the FULL ruleset — atomic on the server
  side; other rules pass through untouched.
* Rules are fetched with full pagination (`Limit=100`, `Offset` loop). The
  API's default page is 20 rules — a truncated fetch must never shrink a
  ruleset under a full-replace API.

Example config (`openfirewall.toml`):

```toml
instanceId = "lh-123456"
ruleName   = "openfirewall"
ipCommand  = "curl -s https://api.ipify.org"
region     = "ap-beijing"
```

### Alibaba (ECS) specifics

* Config: `securityGroupId`, `ruleName`, `ipCommand`, `region` (required, no
  default). The target is the security group id, not an instance id — ECS
  security-group APIs are group-keyed and instances may carry several groups;
  the config pins exactly which group this tool manages.
* Rule encoding: `protocol=ALL`, `port=-1/-1`, `action=accept`,
  `priority=1`, IPv4 CIDR written with an explicit `/32` (IPv6: `/128`).
  Host-length prefixes are stripped when reading, so comparisons use bare IPs
  and a human-made covering range (e.g. `203.0.113.0/24`) is never mistaken
  for the current host IP.
* Only **ingress** rules are managed/fetched (`Direction=ingress`, with
  `NextToken` pagination).
* There is no atomic full-replace on ECS, so an update is a diff:
  1. **Fast path** — exactly one marker rule exists and its family matches
     the new IP: `ModifySecurityGroupRule` swaps the CIDR in one server-side
     atomic call.
  2. **General path** — otherwise `AuthorizeSecurityGroup` (new marker rule)
     FIRST, then `RevokeSecurityGroup` by the stale marker rules' `sgr-` ids.
     Authorize-before-revoke keeps the machine reachable throughout. If the
     process dies between the two calls, both rules exist until the next real
     IP change revokes ALL stale marker rules; until then the old IP merely
     stays allowed.

Example config:

```toml
securityGroupId = "sg-123456"
ruleName        = "openfirewall"
ipCommand       = "curl -s https://api.ipify.org"
region          = "cn-hangzhou"
```

## Credential management — the two vendors differ

The tools only *consume* credentials; provisioning them (sops, files, RAM
roles) is the deployment's business.

* **Tencent (Lighthouse)**: the SDK's **profile credential provider** reads a
  credential **FILE** from env `TENCENTCLOUD_CREDENTIALS_FILE`, else
  `~/.tencentcloud/credentials` (INI `[default]` holding `secret_id` /
  `secret_key`). The Go SDK does NOT consult `/etc/tencentcloud/credentials`
  — if the file lives elsewhere, point the env var at it.
* **Alibaba (ECS)**: the `credentials-go` **default provider chain** —
  environment variables `ALIBABA_CLOUD_ACCESS_KEY_ID` /
  `ALIBABA_CLOUD_ACCESS_KEY_SECRET` (plus `ALIBABA_CLOUD_SECURITY_TOKEN` for
  STS) first, then the Aliyun CLI config, then the credential file (env
  `ALIBABA_CLOUD_CREDENTIALS_FILE` overrides the default
  `~/.alibabacloud/credentials`), then the ECS instance RAM role (metadata
  server). On an ECS box the RAM-role step needs no secret material at all;
  off-box you must supply the environment variables or a credential file.

## Build

```
go build ./...          # both binaries
CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' ./...   # static
```

The static build runs on any Linux distro with no runtime deps.
Distributions/packagers: `buildGoModule`-style hermetic builds from the
module's `go.mod` work out of the box (the module vendors cleanly).

## Troubleshooting

| Symptom | Cause / fix |
|---|---|
| `Config file not found` / `Failed to parse config: … are required` | wrong path or invalid TOML — the missing required fields are listed |
| `Command timed out` / `Command failed` / `Command returned empty output` | the ipCommand did not print exactly one bare IP within 10 s — run it by hand first |
| Tencent `ClientError.CredentialError … could not find config file` | no credential file at `TENCENTCLOUD_CREDENTIALS_FILE` / `~/.tencentcloud/credentials` |
| Tencent signature / `AuthFailure` errors | wrong or revoked keys in the profile file; re-provision |
| Alibaba `Failed to get credentials from any of the providers in the chain` | the chain found nothing: set `ALIBABA_CLOUD_ACCESS_KEY_ID`/`_SECRET`, a credential file (`ALIBABA_CLOUD_CREDENTIALS_FILE`), or bind an instance RAM role |
| `InvalidParameterValue` on a CIDR field | the ipCommand's IP family does not match the rule field written — check what the ipCommand prints (IPv4 vs IPv6) |
| Any API error | printed verbatim after the failing step (`Failed to fetch rules` / `Failed to update rules`); fix and re-run — every run is idempotent |

## License

Apache License 2.0.
