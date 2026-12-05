# Data Model

## Vehicle (from configuration)

| Field | Rules |
|-------|-------|
| index | 1 or 2 |
| name | required, unique, `[a-z0-9_-]+` (used in the topic) |
| spot | rectangle `x,y,w,h` as fractions 0–1 of the picture; inside the picture; spots may not be identical |

## Frame (memory only)

Newest decoded picture and its arrival time. A byte-identical picture does not refresh the time.
Each frame is analyzed at most once, so one stuck picture can never confirm a change.

## Observation

Result of one analysis of one spot: `present`, `absent` or `unknown`, probability, reason for
`unknown` (`low_confidence`, `dark`, `no_model`, `error`, `feed_lost`).

## Published state (per vehicle)

`present`, `absent` or `unknown`. Held in memory only.

| From | Trigger | To |
|------|---------|----|
| (start) | none yet | `unknown` |
| any | same new observation at every analysis for at least the confirmation period | that value |
| any | feed lost, no model, or shutdown | `unknown`, immediately |

A differing observation restarts the confirmation. With a 5 s interval and 10 s period, three
equal observations are needed.

## Picture (stored)

| Field | Rules |
|-------|-------|
| id | UTC timestamp plus short suffix |
| image | JPEG of the full frame |
| source | `interval`, `state_change`, `manual` |
| night | derived from colour saturation |
| marks | per vehicle: `occupied`, `empty`, `unclear` or unset |
| spot_hash | identifies the spot rectangles in force when saved |

Lifecycle: saved to `captures/` → on first mark moved to `dataset/` → kept until the operator
deletes it. Only `captures/` is rotated by `VD_CAPTURE_MAX_BYTES` (oldest first). Saving the
interval and state-change pictures requires `VD_CAPTURE_ENABLED`; manual saves do not.

A mark describes what is visible, so it stays valid if spot rectangles change slightly; the
operator should recheck marks after moving a spot. The marking page shows a hint when a picture's
`spot_hash` differs from the configured spots.

## Model (stored)

| Field | Rules |
|-------|-------|
| id | UTC timestamp |
| per spot | weights and bias of the logistic regression |
| backbone_id | must match the backbone in the image |
| spot_hash | must match the configured spots |
| metrics | picture and day counts, presence cases covered; per spot: accuracy for day and for night, `unknown` rate |
| qualified | not trusted from the file: computed from `metrics` against the gates in force, at activation and at every load |
| failures | list of missed targets, computed together with `qualified` |

Only a qualified model with matching `backbone_id` and `spot_hash` can be active. The file
`models/active` names it; the service re-reads it, so activation needs no restart.

## Training job (memory)

`idle` → `running` → `succeeded` or `failed` (with message). One at a time. A job interrupted by
a restart leaves no model.

## Directory layout

```text
$VD_DATA_DIR/
├── captures/<id>.jpg, <id>.json
├── dataset/<id>.jpg, <id>.json
└── models/<id>.json, active, train.lock
```

If the directory is missing or not writable, detection continues with a readable active model,
otherwise reports `unknown`; the problem is logged.
