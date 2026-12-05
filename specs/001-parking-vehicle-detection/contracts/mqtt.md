# MQTT Contract

`<prefix>` is `VD_MQTT_TOPIC_PREFIX`; `<name>` is a vehicle name.

| Topic | Payload | QoS | Retained |
|-------|---------|-----|----------|
| `<prefix>/<name>/state` | `present`, `absent` or `unknown` | 1 | yes |
| `<prefix>/availability` | `online` or `offline` | 1 | yes |

Payloads are plain text with no quotes, whitespace or other content. The application subscribes
to nothing.

## Behaviour

| Event | Publishes |
|-------|-----------|
| Connect or reconnect | Last Will `offline` registered; both current states, then `online` |
| Confirmed state change | The changed state |
| Feed lost, or no active model | Both `unknown` |
| Orderly stop | Both `unknown`, then `offline` |
| Crash, power loss or network loss | Broker publishes the Last Will `offline`; states stay as last retained |

While the broker is unreachable nothing is queued; only the latest states are sent on reconnect.

## Rule for subscribers

A state is current only while `<prefix>/availability` is `online`.

## Not covered

Changing a vehicle name or the prefix leaves the old retained messages on the broker; delete them
there manually.
