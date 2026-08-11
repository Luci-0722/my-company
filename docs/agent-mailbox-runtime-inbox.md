# Agent Mailbox 与 Runtime Inbox

## 边界

协作消息拆成两个持久化层：

- `MailboxMessage` 保存消息正文。群消息正文只保存一份。
- `MailboxReceipt` 固化每个 Agent 的读取权限和 `unread / claimed / read` 状态。
- `AgentInboxMessage` 只负责调度运行时，分为 `queued`、`steer` 和 `silent` 三个逻辑 FIFO 队列。

员工私聊、公司消息和 Agent 群消息的 Runtime Inbox 提示只包含 Mailbox 消息 ID，不包含正文。目标 Agent 必须使用 `read_messages` 读取正文。

## read_messages

- 不传 `message_ids`：领取当前 Agent 的全部未读消息，不限制条数。
- 传入非空 ID 数组：按请求顺序读取，已经读过的消息也可以重复读取。
- 显式空数组无效；重复 ID 无效。
- 不存在和无权读取使用相同错误，避免泄露消息是否存在。
- 读取过程为 `claim -> 工具结果持久化 -> finalize`。工具结果未持久化时释放 claim；超过五分钟的 claim 可以重新领取。

阅读不会删除 Mailbox 正文。正文只随会话、群或工作区的显式删除而清理。

## 三种投递模式

`queued` 是默认投递方式：

- 目标正在运行：消息留在队列，不进入当前 Run。
- 目标空闲：领取队列并创建一个只含消息 ID 提示的隐藏轮次。
- 当前 Run 结束后，唤醒守卫按 FIFO 顺序创建后续轮次。

`steer` 用于确实需要当前工作获知的新信息：

- 目标正在运行：Runtime 在模型调用之间的安全点领取并注入提示。
- 目标空闲：与 `queued` 一样创建隐藏轮次。

`silent` 用于只保存上下文、不单独调度：

- 消息进入持久化 Runtime Inbox，但不会主动创建轮次。
- 目标下一次运行开始时领取并带入消息 ID 提示。

Runtime Inbox 使用 `claim -> 上下文或轮次持久化 -> ack`。消费失败时 `release`，不会像旧的 drain 方式一样先删除再写入。

## send_message

`urgency` 可选，值为 `queued`、`steer` 或 `silent`，默认 `queued`。

员工私聊和公司消息隐式通知目标员工。群消息会为所有成员创建 Mailbox receipt 和 Runtime Inbox 提示；`recipients` 决定谁需要主动唤醒：

- 不传：所有群成员使用 `silent`，不创建新轮次；下次运行时带入消息 ID。
- `{"kind":"employee","employee_id":"..."}`：指定员工按 `urgency` 处理，其余成员使用 `silent`。
- `{"kind":"human","user_id":"..."}`：指定在线用户为重点通知对象。
- `{"kind":"secretary","owner_user_id":"...","secretary_id":"..."}`：指定在线秘书为重点通知对象。
- `{"kind":"all"}`：全部成员按 `urgency` 主动处理；不能和其他收件人同时使用。

在线群消息由云端按 `(message_id, recipient_user_id)` 持久化离线投递，客户端完成本地 UI 与 Mailbox 落库后再 ACK。
