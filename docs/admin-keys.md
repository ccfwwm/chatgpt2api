# 管理员密钥和桌面对接

主密钥登录后，打开「密钥 → 创建管理员密钥」。每台设备分配一个独立名称。默认权限为账号导入，默认有效期为 90 天。创建成功后明文只显示一次。管理员权限可以登录后台，只有主密钥可以签发、列出、停用或撤销管理员密钥。

桌面端使用「账号导入」权限。点击「复制桌面对接配置」，在桌面端「设置 → 导入与账号 → chatgpt2api」点击「一键对接」，确认通过验证的 HTTPS 地址后保存。复制的内容包含密钥，请勿发送给他人。更换设备或密钥泄露时可立即撤销。轮换时先创建新密钥，测试连接后撤销旧密钥。

## 接口

全部请求使用 Authorization Bearer 鉴权。服务端只存储新密钥的摘要，查询列表仅返回元数据。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | /api/auth/admin-keys | 仅主密钥，列出已签发密钥 |
| POST | /api/auth/admin-keys | 仅主密钥，创建并返回一次性明文 key |
| POST | /api/auth/admin-keys/{id} | 仅主密钥，提交布尔字段 enabled |
| DELETE | /api/auth/admin-keys/{id} | 仅主密钥，永久撤销 |
| GET | /api/auth/check | 检查当前权限、版本及导入能力 |
| GET | /api/accounts?query=邮箱 | 导入密钥只返回精确匹配的邮箱和状态 |
| POST | /api/accounts | 导入密钥仅接受包含单个对象的数组，对象仅包含 email、access_token |

创建请求示例

```json
{"name":"工作站 A","scope":"accounts:import","expires_in_days":90}
```

scope 支持 accounts:import 和 admin。有效期为 1 至 3650 天，传入 0 或省略表示长期有效。导入密钥禁止后台登录、账号删除、配置修改、凭据导出和模型调用。

导入模式支持 added、replaced、already_valid、remote_disabled。邮箱不匹配、上游校验失败和并发写入冲突均不覆盖原记录。已有管理员客户端可使用 X-Account-Import 请求头并传入 at-only 来启用同一模式。未带该头的管理员请求保留原管理接口行为。
