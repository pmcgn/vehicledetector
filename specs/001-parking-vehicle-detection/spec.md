# Feature Specification: Parking Lot Vehicle Presence Detection

**Feature Branch**: `001-parking-vehicle-detection`

**Created**: 2026-12-04

**Status**: Draft

**Input**: User description: "The application receives an RTSP video feed of a parking lot with two vehicles, detects which of the vehicles is present, and publishes the result to an MQTT broker."

**Additional input**: "the application shall run in a linux container"

**Additional input**: "the application shall follow the principles of the 12 factor app to be
cloud native"

**Additional input**: "the connection to the mqtt broker shall optionally support tls. user/pass
shall be optional. if tls is enabled, an insecure flag shall ellow to skip certificate checks"

**Additional input**: "low resource consumption has priority over detection speed"

**Additional input**: "the application shall run on low profile hardware like an n100 cpu"

**Additional input** (given at planning): "a minimal frontend to control training. settings via env
vars"

## Clarifications

### Session 2026-12-04

- Q: In what form should the application publish the vehicle states over MQTT? → A: One topic per
  vehicle containing only the word `present`, `absent` or `unknown`, with no time or name in the
  message.
- Q: Should the application notice when the camera has been moved or knocked out of position?
  → A: No, the camera is assumed never to move, and the operator checks it.
- Q: Does the application need to trust a self-issued broker certificate? → A: Yes, add an
  optional setting for the operator's own certificate authority, so checks stay on.
- Q: Does the container platform need a health check? → A: Yes, an HTTP health endpoint, for
  example for Kubernetes probes.
- Q: When frame capture is enabled, which pictures are saved? → A: One at a set interval plus
  one at each state change, with a storage limit that deletes the oldest first.

## User Scenarios & Testing *(mandatory)*

The users are the operator, who installs and configures the application, and subscribers, the
people or automations that consume the published state.

### User Story 1 - Know Which Vehicle Is Present (Priority: P1)

A subscriber learns, for each of the two known vehicles, whether it is currently in the parking
lot, without anyone looking at the camera.

**Why this priority**: This is the purpose of the application.

**Independent Test**: Play recorded footage of the parking lot as the video feed, subscribe to
the MQTT broker, and compare the published states with what the footage shows.

**Acceptance Scenarios**:

1. **Given** neither vehicle is in the lot, **When** the application evaluates the feed,
   **Then** both vehicles are published as `absent`.
2. **Given** only the first vehicle is in the lot, **When** the application evaluates the feed,
   **Then** the first is published as `present` and the second as `absent`.
3. **Given** only the second vehicle is in the lot, **When** the application evaluates the feed,
   **Then** the second is published as `present` and the first as `absent`.
4. **Given** both vehicles are in the lot, **When** the application evaluates the feed,
   **Then** both are published as `present`.
5. **Given** a vehicle is `absent`, **When** it arrives and stays, **Then** its state changes to
   `present`; the reverse applies when it leaves.
6. **Given** a subscriber connects after the last state change, **When** it subscribes,
   **Then** it immediately receives the current state of both vehicles.

---

### User Story 2 - Trust the Published State (Priority: P2)

A subscriber can tell a real absence apart from a situation in which the application cannot see
or is not running, so that automations do not act on wrong information.

**Why this priority**: A wrong or stale state can trigger wrong actions. The core detection
must exist first.

**Independent Test**: Interrupt the video feed, darken the picture and stop the application, and
check what a subscriber sees in each case.

**Acceptance Scenarios**:

1. **Given** the application is running normally, **When** the video feed is lost or freezes,
   **Then** both vehicles are published as `unknown`.
2. **Given** the picture is too dark or the application is not confident enough to decide, **When** the application evaluates
   the feed, **Then** the affected vehicles are published as `unknown`.
3. **Given** a person or object briefly passes in front of a vehicle, **When** it is gone before
   the confirmation period ends, **Then** the published state does not change.
4. **Given** the application stops or loses power, **When** a subscriber checks availability,
   **Then** the application is shown as offline.

---

### User Story 3 - Run Unattended (Priority: P3)

The operator configures the application once and it keeps working through camera, network and
broker interruptions without manual intervention.

**Why this priority**: Needed for everyday use, but detection can be demonstrated without it.

**Independent Test**: Start with a configuration for a test feed and broker, interrupt each
connection, restore it, and check that publishing resumes on its own.

**Acceptance Scenarios**:

1. **Given** a valid configuration, **When** the application starts, **Then** it connects to the
   feed and broker and publishes the current state without further input.
2. **Given** the video feed was lost, **When** it returns, **Then** the application reconnects
   and publishes the current state.
3. **Given** the broker was unreachable, **When** it returns, **Then** the application
   reconnects and publishes the latest state and availability.
4. **Given** a missing or invalid setting, **When** the application starts, **Then** it stops
   with a message naming the setting.
5. **Given** the container has been removed and created again from the same image and settings,
   **When** it starts, **Then** it resumes publishing without any manual setup inside it.
6. **Given** a broker that allows anonymous access and no username or password is set,
   **When** the application starts, **Then** it connects and publishes.
7. **Given** a broker that requires a username and password and both are set correctly,
   **When** the application starts, **Then** it connects and publishes.
8. **Given** TLS is enabled and the broker has a trusted, matching certificate, **When** the
   application connects, **Then** it publishes over an encrypted connection.
9. **Given** TLS is enabled, the insecure flag is off and the broker's certificate is untrusted,
   expired or for another host name, **When** the application connects, **Then** it refuses the
   connection, publishes nothing and logs the reason.
10. **Given** TLS and the insecure flag are both enabled and the broker has such a certificate,
    **When** the application connects, **Then** it publishes over an encrypted connection and
    logs a warning that the certificate is not checked.
11. **Given** TLS is enabled, the insecure flag is off, the operator has set their own
    certificate authority and the broker's certificate was issued by it for the right host name,
    **When** the application connects, **Then** it publishes over an encrypted connection.

---

### User Story 4 - Train the Detection (Priority: P1)

The operator uses a small web page to collect pictures, mark for each spot whether it is occupied,
train the detection, check its accuracy and put it into use.

**Why this priority**: Without a trained model the application can only report `unknown`.

**Independent Test**: Starting with no model, collect and mark pictures from a test feed, train,
activate, and check that the published states follow the feed.

**Acceptance Scenarios**:

1. **Given** no active model, **When** the application runs, **Then** both states are `unknown`.
2. **Given** saved pictures, **When** the operator marks each spot as occupied, empty or unclear,
   **Then** the marks are kept across restarts.
3. **Given** enough marked pictures, **When** the operator starts training, **Then** progress and
   then the accuracy results are shown, and detection keeps running meanwhile.
4. **Given** a trained model that meets the accuracy targets, **When** the operator activates it,
   **Then** it is used without restarting the application.
5. **Given** a trained model that misses a target, **When** the operator views it, **Then** it
   cannot be activated and the missed target is shown.
6. **Given** no frontend password is set, **When** someone opens the web page, **Then** nothing is
   served except the health endpoint.

### Edge Cases

- The feed is not yet available when the application starts: both states are `unknown` until
  a decision can be confirmed.
- A vehicle changes while the broker is unreachable: after reconnecting, only the latest state
  is published.
- The application is killed or loses power: the last retained states remain on the broker, so
  subscribers must treat them as not current while the availability shows offline.
- A vehicle is partly outside the picture or partly hidden: `unknown` if it cannot be decided.
- Something blocks the view of a spot: obstruction is not detected as such. The state is
  `unknown` only if the picture is too dark or featureless or the application is not confident;
  otherwise it can be wrong. This is a known limitation.
- The camera is moved or knocked out of position: the application does not detect this and may
  publish wrong states, including `absent` for a vehicle that is there, until the operator
  corrects the camera or the spot positions. This is a known limitation.
- Vehicles are arriving or leaving at the moment of evaluation: the state changes only once
  the new situation has lasted for the confirmation period.
- Lighting changes suddenly, for example headlights, shadows or the camera switching between
  colour and infrared: this alone does not change a vehicle's state.
- A vehicle parks in the other vehicle's spot: it is reported as the spot's assigned vehicle.
  This is a known limitation, because identification relies on the spot.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST receive a live RTSP video feed from one camera showing the parking
  lot.
- **FR-002**: System MUST determine separately for each of the two known vehicles whether it is
  `present`, `absent` or `unknown`.
- **FR-003**: System MUST identify each vehicle by its own fixed parking spot: a vehicle is
  `present` when its spot is occupied by a vehicle and `absent` when its spot is empty.
- **FR-004**: System MUST NOT report a spot as occupied because of people, animals, objects
  smaller than a car, shadows or light reflections.
- **FR-005**: System MUST detect presence by day in colour images and by night in the camera's
  infrared images, including across the switch between the two, without operator action.
- **FR-006**: System MUST report `unknown` when it cannot decide with sufficient confidence.
- **FR-007**: System MUST change a published `present` or `absent` state only after the new
  situation has lasted for a configurable confirmation period (default 10 seconds).
- **FR-008**: System MUST report both vehicles as `unknown` when the feed is lost or delivers no
  new frames for a configurable period (default 10 seconds).
- **FR-009**: System MUST publish each vehicle's state to an MQTT broker on every change and
  after every reconnection to the broker.
- **FR-010**: Each vehicle MUST have its own state topic. The message MUST be only the word
  `present`, `absent` or `unknown`, without time, name or other content, and MUST be retained.
  The topic, not the message, identifies the vehicle.
- **FR-011**: System MUST publish its availability, including a Last Will and Testament that
  marks it offline after an unexpected disconnect.
- **FR-012**: Topics and message contents MUST be documented for subscribers, including that a
  retained state is only current while the availability shows online.
- **FR-013**: System MUST reconnect automatically to the feed and to the broker, waiting no more
  than 30 seconds between attempts.
- **FR-014**: Operator MUST be able to set the feed address, broker settings, credentials,
  topics, vehicle names, each vehicle's parking spot in the picture, detection settings,
  thresholds and periods without changing the code.
- **FR-015**: System MUST log connection changes, state changes and errors with timestamps, and
  MUST NOT log credentials.
- **FR-016**: System MUST NOT store video frames unless the operator explicitly enables capture
  or saves a picture on demand,
  MUST NOT send frames to third parties and MUST NOT include images in MQTT messages.
- **FR-017**: A failure while processing a frame MUST NOT stop the application.
- **FR-018**: System MUST run in a Linux container, without a display or interactive input.
- **FR-019**: All settings and credentials MUST be supplied to the container as environment
  variables; the container image and code repository MUST NOT contain credentials or
  site-specific settings.
- **FR-020**: System MUST write its logs to the container's standard output.
- **FR-021**: When capture is enabled, frames MUST be written to storage outside the container
  that the operator chooses.
- **FR-022**: When the container is asked to stop, System MUST publish itself as offline and
  both vehicles as `unknown`, then exit within 10 seconds.

#### Twelve-factor requirements

The application follows the [Twelve-Factor App](https://12factor.net) methodology. FR-019
(config), FR-020 (logs) and FR-022 (disposability) are part of it.

- **FR-023** (codebase): One version-controlled codebase MUST produce every deployment.
- **FR-024** (dependencies): All dependencies MUST be declared with fixed versions and included
  in the image; nothing may be installed or downloaded at run time.
- **FR-025** (backing services): The camera feed and the broker MUST be replaceable, for example
  by a test feed and test broker, through settings alone.
- **FR-026** (build, release, run): Building MUST produce a versioned, unchangeable image. A
  release is one image version plus one set of settings, and running MUST NOT modify either.
- **FR-027** (processes): System MUST NOT depend on data kept inside the container from an
  earlier run. Pictures, marks and models are kept on external storage that the operator
  chooses. After a start, states are `unknown` until confirmed from current frames.
- **FR-028** (port binding): System MUST NOT depend on a web or application server in its
  runtime environment. It serves its health endpoint (FR-045) and training frontend (FR-049)
  itself on a configurable port, and needs no other incoming connections.
- **FR-029** (concurrency): One instance serves one camera as a single process type. More
  cameras would mean more independent instances, not shared state.
- **FR-030** (disposability): System MUST be safe to kill at any moment and restart, and MUST
  start connecting within 10 seconds of the container starting.
- **FR-031** (dev/prod parity): Development, test and production MUST use the same image and
  the same kinds of feed and broker.
- **FR-032** (admin processes): One-off tasks, such as the accuracy evaluation and checking the
  parking spot positions, MUST run from the same image and settings as the application.

#### Broker connection security

- **FR-033**: Operator MUST be able to enable or disable TLS for the broker connection. TLS is
  disabled by default.
- **FR-034**: Username and password MUST be optional. Without them, System MUST connect
  anonymously. A username without a password is allowed; a password without a username is an
  invalid setting.
- **FR-035**: With TLS enabled, System MUST by default verify that the broker's certificate is
  trusted, currently valid and matches the broker's host name.
- **FR-036**: Operator MUST be able to set an insecure flag, off by default, that skips these
  certificate checks while keeping the connection encrypted. System MUST log a warning at every
  start while the flag is in effect. Without TLS the flag has no effect, and System MUST log
  that it is ignored.
- **FR-037**: When a TLS connection fails, System MUST NOT fall back to an unencrypted or
  unverified connection. It retries as described in FR-013.
- **FR-038**: When a username or password is used without TLS, System MUST log a warning that
  they are sent unencrypted.
- **FR-044**: Operator MUST be able to optionally supply their own certificate authority
  certificate, as text in an environment variable. It is trusted in addition to the public
  authorities, and the checks in FR-035 still apply. An unreadable certificate is an invalid
  setting. It has no effect when TLS is disabled or the insecure flag is set.

#### Health

- **FR-045**: System MUST offer an HTTP health endpoint that reports healthy while the
  application is making progress, and reports unhealthy or stops responding when it is not.
- **FR-046**: A feed or broker outage that the application is still retrying MUST NOT make it
  unhealthy, because a restart would not help.
- **FR-047**: The health endpoint MUST NOT return images, vehicle states, settings or
  credentials, and needs no authentication.

#### Frame capture

- **FR-048**: When capture is enabled, System MUST save one picture at a configurable interval
  (default 10 minutes) and one at each state change. It MUST keep the saved pictures within a
  configurable storage limit (default 1 GB) by deleting the oldest captured pictures first. A
  failure to save MUST be logged and MUST NOT stop detection. Pictures the operator has marked
  are not deleted automatically and do not count towards the limit.

#### Training frontend

- **FR-049**: System MUST offer a minimal web frontend that shows the current states, the current
  picture with the parking spots outlined, and the saved pictures.
- **FR-050**: Operator MUST be able to save the current picture on demand and to delete saved
  pictures.
- **FR-051**: Operator MUST be able to mark each spot in a saved picture as occupied, empty or
  unclear.
- **FR-052**: Operator MUST be able to start training from the marked pictures and see whether it
  is running, succeeded or failed.
- **FR-053**: System MUST evaluate each trained model on pictures not used to fit it, and show
  accuracy for day and night, the `unknown` rate and the number of pictures used.
- **FR-054**: System MUST allow activation only of a model that meets the configured targets
  (defaults: SC-001 and SC-002), applied to each parking spot separately. The check uses the
  targets in force at activation and whenever the model is loaded. An earlier model that meets
  them can be activated again.
- **FR-055**: Without an active model that matches the configured parking spots, System MUST
  report `unknown`.
- **FR-056**: The frontend MUST require a password, set as an environment variable. Without one,
  the frontend is disabled.

#### Resource consumption

- **FR-039**: Low resource consumption has priority over detection speed. Where the two
  conflict, System MUST use fewer resources, as long as the accuracy targets (SC-001, SC-002)
  and the time limits (SC-003, SC-004) are still met.
- **FR-040**: System MUST analyze the picture at intervals rather than every frame. The interval
  is configurable (default 5 seconds) and MUST be shorter than the confirmation period;
  otherwise it is an invalid setting.
- **FR-041**: Each analysis MUST use the newest picture from the feed, and loss or freezing of
  the feed MUST still be detected as described in FR-008.
- **FR-042**: System MUST NOT require a discrete graphics card or an add-on accelerator. It MAY
  use the processor's integrated graphics where that lowers resource consumption, and MUST
  still work when the container has no access to it.
- **FR-043**: System MUST run on low-power x86-64 hardware, with the Intel N100 processor as the
  reference host.

### Key Entities

- **Vehicle**: One of the two known vehicles; has a configured name and an assigned parking
  spot.
- **Parking Spot**: The area of the camera picture in which one vehicle parks.
- **Presence State**: `present`, `absent` or `unknown` for one vehicle.
- **Availability**: Whether the application is online or offline.
- **Picture**: A saved camera image used for training.
- **Mark**: The operator's judgement of one spot in a picture: `occupied`, `empty` or `unclear`.
- **Model**: The trained detection with its accuracy results; at most one is active.
- **Training Job**: One run that produces and evaluates a model.
- **Configuration**: Feed and broker settings, topics, vehicle definitions, thresholds and
  periods.

Terms: a *frame* is an image from the live feed and a *picture* is a saved one. *Labelled* and
*marked* mean the same. An `occupied` mark corresponds to the state `present`, `empty` to
`absent`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: On a labelled set of at least 200 frames from the real camera, covering all four
  presence cases in both daylight and infrared night images and the weather conditions the site
  experiences, at least 99% of `present` and `absent` decisions are correct, for each parking spot and for
  day and night separately.
- **SC-002**: On the same set, no more than 5% of decisions for unobstructed vehicles are
  `unknown`, for each parking spot.
- **SC-003**: A subscriber receives an arrival or departure within 30 seconds of the vehicle
  coming to rest or leaving the view.
- **SC-004**: Loss of the video feed is visible to subscribers within 30 seconds.
- **SC-005**: After a feed or broker outage ends, correct publishing resumes within 60 seconds
  without manual action.
- **SC-006**: The application runs for 7 consecutive days without manual intervention.
- **SC-007**: The same image version moves from test to production with only settings changed.
- **SC-008**: With feed and broker available, correct states are published within 60 seconds of
  the container starting, including after it was killed.
- **SC-010**: If the application hangs, the health endpoint shows it within 60 seconds.
- **SC-009**: With a feed of up to 1280×720 and default settings, the application uses on
  average no more than 25% of one processor core and never more than 512 MB of memory on an
  Intel N100 host without use of its integrated graphics, measured over 24 hours. The memory
  limit also applies while training; the processor average excludes training.

## Assumptions

- There is one fixed camera whose position and viewing angle do not change. The operator is
  responsible for checking this; automatic detection of camera movement is out of scope.
- The two vehicles are known in advance and change rarely.
- Each vehicle always parks in its own spot, and the two spots are separately visible.
- No other vehicle ever parks in either spot.
- The camera provides usable infrared images at night, covering both spots.
- An MQTT broker and an RTSP-capable camera already exist and are reachable on the local
  network.
- With verification on, the broker's certificate is issued by a public authority or by the
  operator's own authority (FR-044). Client certificates are out of scope.
- TLS settings apply to the broker connection only, not to the camera feed.
- The camera can provide a feed of up to 1280×720 at a modest frame rate, for example as a
  secondary stream, with both spots still clearly visible.
- The camera sends a complete picture (keyframe) at least every 5 seconds. A longer interval
  can look like a lost feed.
- The resource limits in SC-009 are initial values, to be confirmed by measurement on the
  reference host.
- Detection runs on equipment the operator controls.
- The operator provides a Linux container host that can reach the camera and the broker, and
  that restarts the container after a crash or host reboot. Restarting an unhealthy container is
  also the host platform's task.
- The health endpoint is reachable only from networks the operator trusts.
- The host is an Intel N100 class machine, possibly shared with other services. Other processor
  architectures, such as ARM, are out of scope.
- Reading license plates is not required.
- The only user interface is the minimal training frontend. History or statistics,
  notifications and support for more cameras or vehicles are out of scope.
- The frontend is used from a trusted network; encryption for it, if wanted, is provided by the
  host, for example by a reverse proxy.
- The default periods and accuracy figures are initial values and may be revised once real
  footage is available.
