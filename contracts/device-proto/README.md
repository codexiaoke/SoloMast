# 设备协议 v1

面板在专用 TLS 监听地址接受设备主动连接。邀请包含面板信任根、工作空间和一次性随机凭证，默认十分钟失效。设备本地生成密钥，通过已验证的 TLS 连接向 POST /pair 提交公钥和邀请，收到限定设备和空间的客户端证书。同机安装使用只交付给两个服务的一次性凭证和回环地址。客户端私钥不上传。

GET /connect 升级为双向 TLS WebSocket。服务端以证书绑定身份查询设备，拒绝未绑定或已撤销的设备。JSON 消息使用 kind 区分 snapshot、action、result、open、input、output、close。请求和终端流以 id 关联。每次心跳更新设备状态，连接断开即停止接收操作，失联时不自动重放命令。交互终端独立检查浏览器来源和会话，关闭或撤权时断开。普通操作没有执行任意命令的字段。

设备在 snapshot 中上报 hostingMode 和 rootAccess，缺省为 restricted 和 false。仅本机明确授权的 full 设备可上报 rootAccess=true。文件、服务控制和终端新建请求携带调用方看到的 rootAccess，设备在执行前比对本地策略，值不符即拒绝。此字段不授予权限。普通升级不扩大旧设备权限。受限托管使用相对 /srv/solomast 的路径，空路径代表授权目录。完全托管 full 使用以 / 开始的规范绝对路径。设备根据本机策略核对 target 和 destination 的格式，拒绝与模式不符的旧页面请求。目录响应中的 writable 表示当前目录可写，文件行 readOnly 表示仅可读取。move 和 copy 使用 destination 指定同一授权目录内的目标，不覆盖已有项。upload 和 download 使用 payload 传输标准 Base64，解码后不超过 1 MiB。read 和 save 只处理 256 KiB 以内的 UTF-8 文本。文件变更使用 revision 检查内容版本。fileRevision 单独获取内容版本，复制、移动、重命名及删除无需将原文件传到浏览器。

面板托管的终端会话复用现有 open / input / output / close 消息。浏览器以同源 WebSocket 请求 terminal?session=会话编号，重新鉴权后独占接入，首帧 JSON 的 history 为最近输出的 Base64，随后按二进制流输出。客户端断开不终止受管会话。省略 session 时仍创建随连接关闭的临时终端。
