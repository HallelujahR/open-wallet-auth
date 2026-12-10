# 接入指南

这份文档描述业务系统如何接入 Open Wallet Auth。认证服务只负责登录、签发 Token、暴露 JWKS；业务系统仍然保留自己的业务用户资料、订单、内容、权限等数据。

让 AI 在新业务仓库中执行接入，可使用根目录的 [AI 接入执行指南](../AI_AUTH_INTEGRATION.md)：包含部署情况确认、用户手动配置清单、业务代码要求与接入进度记录模板。

## 接入模型

```text
Browser UI
  -> Open Wallet Auth: 创建 nonce、校验签名、获取 JWT
  -> Business API: 携带 Authorization: Bearer <access_token>

Business API
  -> Open Wallet Auth JWKS: 获取公钥
  -> Local JWT Middleware: 校验 issuer、audience、signature、expiry
  -> Business Logic: 使用 user_id/client_id/wallets 做业务处理
```

## 前端钱包登录流程

1. 检查浏览器是否存在 `window.ethereum`。
2. 调用 `eth_requestAccounts` 获取钱包地址。
3. 调用认证服务 `POST /api/v1/wallet/nonce`，传入钱包地址、当前域名、链 ID。
4. 使用钱包对返回的 `message` 调用 `personal_sign`。
5. 调用认证服务 `POST /api/v1/wallet/verify`，传入 `client_id`、地址、nonce、签名。
6. 保存返回的 `access_token` 和 `refresh_token`。
7. 调用业务接口时，在请求头中携带 `Authorization: Bearer <access_token>`。

## 业务系统需要做什么

业务系统不需要保存用户密码，也不需要自己验证钱包签名。

业务系统需要做三件事：

- 创建自己的 `client_id`，例如 `example-app`。
- 在 API 网关或后端中校验 JWT。
- 用 JWT 中的 `sub` 作为认证服务用户 ID，用 `client_id` 区分登录来源，用 `wallets` 读取已验证的钱包地址。

Go/Gin 后端可以参考：[Gin API JWT 校验示例](../examples/gin-api)。

通用前端可以参考：[通用认证前端 Demo](../examples/universal-auth-demo)。当前后端已支持邮箱密码、手机号验证码登录、钱包登录，以及 Google/GitHub OAuth start/callback。邮箱验证码接口用于邮箱验证、邮箱绑定和密码重置，不是独立的邮箱验证码登录方式。短信和邮件发送可以通过 `phone.provider`、`email.provider` 接入 Webhook、SMTP、阿里云短信等服务商；Google/GitHub 需要先配置对应 provider 的 `client_id` 和 `client_secret`。

## 统一登录页接入

如果希望用户体验更统一，业务系统可以不再实现自己的登录表单，而是直接跳转到 Open Wallet Auth 登录页：

```text
https://auth.example.com/login?client_id=example-app&return_uri=https%3A%2F%2Fapp.example.com%2Fauth%2Fcallback
```

参数说明：

- `client_id`：业务系统在认证中台中的应用 ID。
- `return_uri`：认证成功后返回业务系统的地址。

建议在“接入应用”的 `allowed_redirect_uris` 中登记完整回调地址。已有白名单时，服务端按完整 HTTP(S) URL 精确匹配，包括路径、查询参数和 hash，不支持通配符。为兼容线上旧系统，未配置白名单且未传 `state` 的旧流程继续沿用原有协议；携带 `state` 的流程必须登记回调地址。新应用应始终登记白名单。登录页与 OAuth 回调均保留业务 `state`，并与 token 一起放在 fragment 中返回。

同一浏览器登录多个系统账号后，统一登录页会列出各个有效账号，用户可选择其中一个继续、使用其他账号，或单独退出某个账号。账号分别保存在 HttpOnly Cookie 中，旧版单账号 Cookie 会在读取列表时自动兼容迁移；页面不会把刷新令牌保存到 localStorage。

自建同源账号选择页可以使用以下接口（请求须携带 Cookie）：

- `GET /api/v1/auth/sessions?client_id=example-app`：返回 `data.items`，含 `session_id` 和账号展示资料，不返回凭证。
- `POST /api/v1/auth/session/login`：传入 `client_id`、列表中的 `session_id` 和可选 `return_uri`。多个账号存在时必须明确选择；会话失效返回错误，不会自动换成另一个账号。
- `POST /api/v1/auth/sessions/logout`：传入 `{ "session_id": "..." }` 退出一个账号，或 `{ "all": true }` 退出该浏览器中的全部账号。不会吊销其他设备的独立会话。

`session_id` 只是选择标识，不能代替 Cookie 认证；目标应用的用户白名单仍会在登录时校验。

登录页展示的业务系统名称来自认证中台“接入应用”中的应用名称，不从 URL 参数读取，避免前端参数被随意篡改。

统一登录页完成邮箱、手机、Google、GitHub 或钱包登录后，会跳转到：

```text
https://app.example.com/auth/callback#access_token=...&token_type=Bearer&expires_at=...
```

业务系统回调页读取 URL fragment 中的 `access_token`，再交给自己的后端换取本地业务 token 或本地 session。这样业务系统不用保存认证密码，也不用复制第三方登录和钱包登录 UI。

前端推荐使用 Web SDK 处理跳转和回调，避免每个业务系统重复拼 URL、保存回跳地址、解析 fragment：

```ts
import { createAuthClient } from "@open-wallet-auth/web";

const auth = createAuthClient({
  authBaseURL: "https://auth.example.com",
  clientID: "example-app",
  returnURI: `${window.location.origin}/auth/callback`,
});

auth.login({ redirect: window.location.pathname });
```

后端如果需要做老用户无感迁移、邮箱密码代登录或 profile 校验，可以使用 Node SDK 或 Go SDK。SDK 只封装认证协议，业务系统仍然保留自己的用户表和业务 token。

统一登录页的品牌和登录方式在管理后台配置：

- 路径：`/console/settings`
- Tab：`登录页 Login`
- 可配置项：品牌名称、品牌标识、左侧主标题（支持换行）、副标题、注册入口、手机号登录、GitHub、Google、钱包登录。

左侧主标题保存后无需重启或部署；已打开且可见的登录页每 5 秒读取最新配置，切回页面时也会立即刷新，填写中的表单不会被清空。留空恢复默认标题。

短信和邮件服务商配置见：[短信和邮件服务商接入](PROVIDERS.zh-CN.md)。

## 统一账号修改密码

业务平台可在「账号安全」中链接到中台的 `/account/password?client_id=example-app&account_id=<统一身份ID>`。应用标识和当前账号的统一身份 ID（已验证的 JWT `sub` 或 profile 的 `data.id`）按实际值编码。所有账号均可打开此入口。中台按 ID 匹配有效会话，直接显示当前账号。目标会话过期时提示重新登录。无密码账号会看到其已绑定的登录方式及无法修改密码的提示。

用户核对只读邮箱，填写旧密码，并输入两次新密码。两次输入一致且旧密码验证通过后，统一账号的邮箱登录密码更新，无需邮件验证码。仅使用钱包、GitHub 或 Google 的用户继续使用原方式登录。建议在新标签页打开，完成后关闭即可返回原业务。业务系统无需处理密码或改密回调。

## 旧密码无感迁移

很多已有业务系统会使用旧的密码哈希算法，例如 `hmac_sha1`、`sha1` 或 `md5`。Open Wallet Auth 支持把这些旧密码哈希导入 `legacy_credentials`，并在用户第一次使用旧密码登录成功后自动升级为当前 bcrypt 哈希。

推荐流程：

1. 按邮箱或手机号匹配、导入旧业务系统用户。
2. 将旧密码哈希写入 `legacy_credentials`，记录 `source`、`hash_type`、`password_hash` 和可选 `salt`。
3. 如果目标应用开启了 `clients.whitelist_enabled`，同步把用户加入该应用白名单。
4. 邮箱密码登录时，Open Wallet Auth 先校验 bcrypt；bcrypt 失败后，再校验该用户仍处于 `active` 状态的旧密码凭证。
5. 旧密码校验成功后，Open Wallet Auth 会立即把明文密码重新保存为 bcrypt，并把旧凭证标记为 `migrated`。

这个能力是通用迁移能力，不应该在认证中心写入某个具体业务系统的专属密码逻辑。

钱包登录是否需要让用户自选钱包：建议需要。现代浏览器可能同时安装 MetaMask、Rabby、OKX Wallet 等多个 EIP-1193 钱包。Demo 支持 EIP-6963 多钱包发现，能发现多个钱包时让用户选择；如果只发现一个注入钱包，则自动使用默认钱包。

示例里的业务接口不会每次请求都回调认证服务，而是通过 `/.well-known/jwks.json` 拉取公钥，在本地校验：

- JWT 签名
- `issuer`
- `audience`
- 过期时间
- `kid` 对应的公钥

## 用户表怎么处理

认证服务的 `users` 表只表示统一身份，不等于业务系统的完整用户资料表。

推荐业务系统保留自己的轻量用户资料表：

```sql
CREATE TABLE app_users (
  id VARCHAR(64) PRIMARY KEY,
  auth_user_id VARCHAR(64) NOT NULL UNIQUE,
  display_name VARCHAR(128),
  avatar VARCHAR(512),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

首次收到一个合法 JWT 时，如果本业务库没有对应的 `auth_user_id`，可以自动创建一条业务资料记录。

## 多系统登录识别

Open Wallet Auth 通过 `client_id` 识别用户登录的是哪个系统。

- `client_id=default`：默认应用
- `client_id=example-app`：示例业务系统
- `audience`：写入 JWT 的受众，业务系统校验 JWT 时必须匹配
- `user_clients`：认证服务侧记录用户和业务系统的登录关系

这样两个系统可以共用一套登录服务，但每个系统仍然能知道“这个用户是登录到我这里”。

## 推荐落地顺序

1. 部署认证服务和 PostgreSQL。
2. 创建业务系统对应的 client。
3. 在业务系统前端接入钱包登录按钮。
4. 在业务系统后端加入 JWT middleware。
5. 根据 JWT 的 `sub` 自动创建或关联本业务用户资料。
6. 根据需要开放用户资料、钱包绑定、OAuth 绑定和后台身份管理能力。
