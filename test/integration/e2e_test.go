//go:build e2e

// End-to-end tests of the release image: real binary, ffmpeg, RTSP server and
// Mosquitto broker. Scenario numbers refer to quickstart.md.
package integration

import (
	"bufio"
	"fmt"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"vehicledetector/internal/config"
	"vehicledetector/internal/store"
)

const (
	spot1    = "0.05,0.25,0.40,0.70"
	spot2    = "0.55,0.25,0.40,0.70"
	password = "test-password"
	baseURL  = "http://127.0.0.1:8080"
	rtspURL  = "rtsp://127.0.0.1:8554/cam"
)

// ---- processes

type process struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func startProcess(t *testing.T, env []string, logTo io.Writer, name string, args ...string) *process {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = logTo, logTo
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", name, err)
	}
	p := &process{cmd, make(chan struct{})}
	go func() { _ = cmd.Wait(); close(p.done) }()
	return p
}

func (p *process) stop(sig syscall.Signal, within time.Duration) bool {
	if p == nil {
		return true
	}
	_ = p.cmd.Process.Signal(sig)
	select {
	case <-p.done:
		return true
	case <-time.After(within):
		_ = p.cmd.Process.Kill()
		<-p.done
		return false
	}
}

func waitPort(t *testing.T, address string) {
	t.Helper()
	eventually(t, 15*time.Second, "port "+address, func() bool {
		c, err := net.DialTimeout("tcp", address, time.Second)
		if err == nil {
			_ = c.Close()
		}
		return err == nil
	})
}

func eventually(t *testing.T, within time.Duration, what string, cond func() bool) time.Duration {
	t.Helper()
	start := time.Now()
	for !cond() {
		if time.Since(start) > within {
			t.Fatalf("not within %s: %s", within, what)
		}
		time.Sleep(200 * time.Millisecond)
	}
	return time.Since(start)
}

// ---- subscriber

type subscriber struct {
	mu     sync.Mutex
	latest map[string]string
	client mqtt.Client
}

func subscribe(t *testing.T) *subscriber {
	t.Helper()
	s := &subscriber{latest: map[string]string{}}
	opts := mqtt.NewClientOptions().AddBroker("tcp://127.0.0.1:1883").SetClientID("e2e-subscriber").
		SetAutoReconnect(true).SetConnectRetry(true).SetConnectRetryInterval(500 * time.Millisecond).
		SetMaxReconnectInterval(time.Second).
		SetOnConnectHandler(func(c mqtt.Client) {
			c.Subscribe("lot/#", 1, func(_ mqtt.Client, m mqtt.Message) {
				s.mu.Lock()
				s.latest[m.Topic()] = string(m.Payload())
				s.mu.Unlock()
			})
		})
	s.client = mqtt.NewClient(opts)
	if token := s.client.Connect(); !token.WaitTimeout(10*time.Second) || token.Error() != nil {
		t.Fatal("subscriber cannot connect", token.Error())
	}
	t.Cleanup(func() { s.client.Disconnect(100) })
	return s
}

func (s *subscriber) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.latest)
}

func (s *subscriber) current() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.latest["lot/car1/state"] + "," + s.latest["lot/car2/state"] + "," + s.latest["lot/availability"]
}

func (s *subscriber) expect(t *testing.T, within time.Duration, want string) {
	t.Helper()
	start := time.Now()
	for s.current() != want {
		if time.Since(start) > within {
			t.Fatalf("want %q within %s, have %q", want, within, s.current())
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Logf("%q after %.1fs", want, time.Since(start).Seconds())
}

func states(s scene) string {
	word := func(b bool) string {
		if b {
			return "present"
		}
		return "absent"
	}
	return word(s.car1) + "," + word(s.car2) + ",online"
}

// ---- camera

type camera struct {
	file string
	p    *process
	seed uint64
}

// show replaces the picture the camera sees; the stream keeps running.
func (c *camera) show(t *testing.T, img image.Image) {
	t.Helper()
	tmp := c.file + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if err := os.Rename(tmp, c.file); err != nil {
		t.Fatal(err)
	}
}

func (c *camera) scene(t *testing.T, s scene) {
	t.Helper()
	c.seed++
	c.show(t, render(s, 5000+c.seed))
}

func (c *camera) start(t *testing.T) {
	t.Helper()
	// Moving noise makes every picture differ, as with a real sensor. One keyframe
	// every 5 s is the longest interval the application allows.
	c.p = startProcess(t, nil, io.Discard, "ffmpeg", "-hide_banner", "-loglevel", "error",
		"-re", "-f", "image2", "-loop", "1", "-framerate", "5", "-i", c.file,
		"-vf", "noise=alls=4:allf=t", "-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency",
		"-g", "25", "-pix_fmt", "yuv420p", "-f", "rtsp", "-rtsp_transport", "tcp", rtspURL)
}

func (c *camera) stop() { c.p.stop(syscall.SIGKILL, 5*time.Second); c.p = nil }

// ---- application

type logBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func appEnv(data string, extra ...string) []string {
	return append([]string{
		"VD_RTSP_URL=" + rtspURL,
		"VD_VEHICLE1_NAME=car1", "VD_VEHICLE1_SPOT=" + spot1,
		"VD_VEHICLE2_NAME=car2", "VD_VEHICLE2_SPOT=" + spot2,
		"VD_MQTT_HOST=127.0.0.1", "VD_MQTT_TOPIC_PREFIX=lot",
		"VD_DATA_DIR=" + data, "VD_UI_PASSWORD=" + password,
		// Test data only: far fewer pictures than production requires.
		"VD_EVAL_MIN_PICTURES=40",
	}, extra...)
}

func startApp(t *testing.T, log *logBuffer, env []string) *process {
	t.Helper()
	p := startProcess(t, env, log, "vehicledetector", "serve")
	t.Cleanup(func() { p.stop(syscall.SIGKILL, time.Second) })
	return p
}

func request(t *testing.T, method, path, login string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, baseURL+path, strings.NewReader(url.Values{}.Encode()))
	if login != "" {
		req.SetBasicAuth("admin", login)
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

// seed stores marked pictures with ids backdated over two days.
func seed(t *testing.T, data string, perCase int, offset uint64) {
	t.Helper()
	st, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	hash := store.SpotHash([2]config.Vehicle{
		{Index: 1, Name: "car1", Spot: config.Rect{X: 0.05, Y: 0.25, W: 0.40, H: 0.70}},
		{Index: 2, Name: "car2", Spot: config.Rect{X: 0.55, Y: 0.25, W: 0.40, H: 0.70}},
	})
	mark := func(b bool) store.Mark {
		if b {
			return store.Occupied
		}
		return store.Empty
	}
	n := offset
	for day := range 2 {
		for _, night := range []bool{false, true} {
			for c := range 4 {
				for range perCase {
					n++
					s := scene{car1: c&1 != 0, car2: c&2 != 0, night: night}
					taken := time.Date(2026, 1, 10+day, 12, 0, int(n%60), 0, time.UTC).Add(time.Duration(n) * time.Millisecond)
					p, err := st.SavePicture(render(s, n), store.SourceManual, night, hash, taken)
					if err != nil {
						t.Fatal(err)
					}
					if err := st.SetMarks(p.ID, [2]store.Mark{mark(s.car1), mark(s.car2)}); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
}

var activateForm = regexp.MustCompile(`action="(/models/[^"]+/activate)"`)

// trainViaFrontend starts a training and returns the training page afterwards.
func trainViaFrontend(t *testing.T) string {
	t.Helper()
	if code, body := request(t, "POST", "/training", password); code != http.StatusSeeOther {
		t.Fatal("start training", code, body)
	}
	var page string
	took := eventually(t, 3*time.Minute, "training to finish", func() bool {
		_, page = request(t, "GET", "/training", password)
		return !strings.Contains(page, "<strong>running</strong>")
	})
	t.Logf("training took %.1fs", took.Seconds())
	if !strings.Contains(page, "<strong>succeeded</strong>") {
		t.Fatal("training did not succeed:\n" + page)
	}
	return page
}

func dirBytes(dir string) (total int64, files int) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			total += info.Size()
			files++
		}
	}
	return total, files
}

// peakMemory reads the highest resident size of a process in KiB.
func peakMemory(pid int) string {
	f, err := os.Open(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return "?"
	}
	defer f.Close()
	for s := bufio.NewScanner(f); s.Scan(); {
		if v, ok := strings.CutPrefix(s.Text(), "VmHWM:"); ok {
			return strings.TrimSpace(v)
		}
	}
	return "?"
}

func TestEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	data := filepath.Join(tmp, "data")
	log := &logBuffer{}
	t.Cleanup(func() {
		if t.Failed() {
			out := log.String()
			t.Log("application log (end):\n" + out[max(0, len(out)-6000):])
		}
	})

	brokerStart := func() *process {
		p := startProcess(t, nil, io.Discard, "mosquitto", "-c", "/etc/e2e/mosquitto.conf")
		waitPort(t, "127.0.0.1:1883")
		return p
	}
	broker := brokerStart()
	t.Cleanup(func() { broker.stop(syscall.SIGKILL, time.Second) })
	rtsp := startProcess(t, nil, io.Discard, "mediamtx", "/etc/e2e/mediamtx.yml")
	t.Cleanup(func() { rtsp.stop(syscall.SIGKILL, time.Second) })
	waitPort(t, "127.0.0.1:8554")

	cam := &camera{file: filepath.Join(tmp, "scene.png")}
	cam.scene(t, scene{})
	cam.start(t)
	t.Cleanup(cam.stop)

	sub := subscribe(t)
	app := startApp(t, log, appEnv(data))

	t.Run("1 no model gives unknown", func(t *testing.T) {
		sub.expect(t, 30*time.Second, "unknown,unknown,online")
		eventually(t, 20*time.Second, "healthcheck command", func() bool {
			return exec.Command("vehicledetector", "healthcheck").Run() == nil
		})
		if code, _ := request(t, "GET", "/", ""); code != http.StatusUnauthorized {
			t.Fatal("frontend without login", code)
		}
		eventually(t, 20*time.Second, "picture on the status page", func() bool {
			code, _ := request(t, "GET", "/snapshot.jpg", password)
			return code == http.StatusOK
		})
		if code, _ := request(t, "POST", "/pictures", password); code != http.StatusSeeOther {
			t.Fatal("save on demand", code)
		}
	})

	t.Run("3 too few pictures cannot be activated", func(t *testing.T) {
		seed(t, data, 1, 0) // 16 pictures
		page := trainViaFrontend(t)
		if !strings.Contains(page, "Cannot be activated") || !strings.Contains(page, "need 40") || activateForm.MatchString(page) {
			t.Fatal(page)
		}
	})

	t.Run("2 train and activate", func(t *testing.T) {
		seed(t, data, 5, 100) // 80 more
		page := trainViaFrontend(t)
		m := activateForm.FindStringSubmatch(page)
		if m == nil {
			t.Fatal("no qualified model:\n" + page)
		}
		if code, body := request(t, "POST", m[1], password); code != http.StatusSeeOther {
			t.Fatal("activate", code, body)
		}
		sub.expect(t, 30*time.Second, "absent,absent,online")
		t.Logf("peak memory of the service after two trainings: %s", peakMemory(app.cmd.Process.Pid))
	})

	t.Run("4 four presence cases day and night", func(t *testing.T) {
		for _, night := range []bool{false, true} {
			for _, c := range []int{1, 2, 3, 0} {
				s := scene{car1: c&1 != 0, car2: c&2 != 0, night: night}
				cam.scene(t, s)
				t.Logf("scene %+v", s)
				sub.expect(t, 30*time.Second, states(s))
			}
		}
	})

	both := scene{car1: true, car2: true}

	t.Run("dark picture gives unknown", func(t *testing.T) {
		cam.show(t, image.NewRGBA(image.Rect(0, 0, width, height)))
		sub.expect(t, 30*time.Second, "unknown,unknown,online")
		cam.scene(t, both)
		sub.expect(t, 30*time.Second, states(both))
	})

	t.Run("5 feed loss", func(t *testing.T) {
		cam.stop()
		sub.expect(t, 30*time.Second, "unknown,unknown,online")
		if code, body := request(t, "GET", "/healthz", ""); code != 200 || body != "ok" {
			t.Fatal("health during feed outage", code, body)
		}
	})

	t.Run("6 feed and broker recovery", func(t *testing.T) {
		cam.start(t)
		sub.expect(t, 60*time.Second, states(both))
		broker.stop(syscall.SIGKILL, 5*time.Second)
		sub.forget() // the test broker keeps nothing across restarts
		time.Sleep(5 * time.Second)
		if code, _ := request(t, "GET", "/healthz", ""); code != 200 {
			t.Fatal("health during broker outage", code)
		}
		broker = brokerStart()
		sub.expect(t, 60*time.Second, states(both))
	})

	t.Run("7 orderly stop and kill", func(t *testing.T) {
		if !app.stop(syscall.SIGTERM, 10*time.Second) {
			t.Fatal("did not exit within 10 s")
		}
		sub.expect(t, 5*time.Second, "unknown,unknown,offline")

		app = startApp(t, log, appEnv(data))
		sub.expect(t, 60*time.Second, states(both))
		app.stop(syscall.SIGKILL, 5*time.Second)
		// Last Will: offline, while the last states remain.
		sub.expect(t, 30*time.Second, "present,present,offline")
	})

	t.Run("14 correct states after a restart", func(t *testing.T) {
		sub.forget()
		app = startApp(t, log, appEnv(data))
		sub.expect(t, 60*time.Second, states(both))
		app.stop(syscall.SIGTERM, 10*time.Second)
	})

	t.Run("admin commands", func(t *testing.T) {
		for _, command := range []string{"evaluate", "snapshot", "train"} {
			cmd := exec.Command("vehicledetector", command)
			cmd.Env = append(os.Environ(), appEnv(data)...)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v\n%s", command, err, out)
			}
		}
		if info, err := os.Stat(filepath.Join(data, "snapshot.jpg")); err != nil || info.Size() == 0 {
			t.Fatal("no snapshot", err)
		}
	})

	t.Run("9 no password disables the frontend", func(t *testing.T) {
		env := appEnv(data, "VD_UI_PASSWORD=")
		p := startApp(t, log, env)
		defer p.stop(syscall.SIGTERM, 10*time.Second)
		waitPort(t, "127.0.0.1:8080")
		for path, want := range map[string]int{"/": 404, "/training": 404, "/healthz": 200} {
			if code, _ := request(t, "GET", path, password); code != want {
				t.Fatal(path, code)
			}
		}
	})

	t.Run("11 capture limit", func(t *testing.T) {
		_, marked := dirBytes(filepath.Join(data, "dataset"))
		const limit = 150_000
		p := startApp(t, log, appEnv(data, "VD_CAPTURE_ENABLED=true", "VD_CAPTURE_INTERVAL=1s", fmt.Sprintf("VD_CAPTURE_MAX_BYTES=%d", limit)))
		defer p.stop(syscall.SIGTERM, 10*time.Second)
		time.Sleep(25 * time.Second)
		size, files := dirBytes(filepath.Join(data, "captures"))
		if size > limit || files == 0 {
			t.Fatalf("captures: %d bytes in %d files", size, files)
		}
		if _, now := dirBytes(filepath.Join(data, "dataset")); now != marked {
			t.Fatalf("marked pictures changed: %d to %d", marked, now)
		}
	})

	t.Run("invalid setting names the variable", func(t *testing.T) {
		cmd := exec.Command("vehicledetector", "serve")
		cmd.Env = append(os.Environ(), appEnv(data, "VD_ANALYZE_INTERVAL=1h")...)
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "VD_ANALYZE_INTERVAL") {
			t.Fatal(err, string(out))
		}
	})

	if strings.Contains(log.String(), password) {
		t.Fatal("password found in the log")
	}
}
