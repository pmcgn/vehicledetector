//go:build e2e

package integration

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// cpuSeconds returns the CPU time used by a process and by each of its children.
func cpuSeconds(pid int) (self, children float64, childPIDs []int) {
	read := func(p int) (ppid int, seconds float64) {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", p))
		if err != nil {
			return 0, 0
		}
		// Fields after the command name: state, ppid, ... utime (14th), stime.
		f := strings.Fields(string(data)[strings.LastIndexByte(string(data), ')')+1:])
		ppid, _ = strconv.Atoi(f[1])
		u, _ := strconv.Atoi(f[11])
		s, _ := strconv.Atoi(f[12])
		return ppid, float64(u+s) / 100 // USER_HZ
	}
	_, self = read(pid)
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		p, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if parent, seconds := read(p); parent == pid {
			children += seconds
			childPIDs = append(childPIDs, p)
		}
	}
	return self, children, childPIDs
}

// TestResources reports CPU and memory of the service and its ffmpeg process
// with a 1280x720 stream. Run it on the target host:
//
//	docker run --rm -e E2E_MEASURE=5m vehicledetector:e2e -test.run Resources -test.v -test.timeout=0
//
// It indicates, but does not replace, the 24 h measurement of SC-009.
func TestResources(t *testing.T) {
	duration, err := time.ParseDuration(os.Getenv("E2E_MEASURE"))
	if err != nil {
		t.Skip("set E2E_MEASURE to a duration to measure")
	}
	tmp := t.TempDir()
	data := filepath.Join(tmp, "data")
	broker := startProcess(t, nil, io.Discard, "mosquitto", "-c", "/etc/e2e/mosquitto.conf")
	t.Cleanup(func() { broker.stop(syscall.SIGKILL, time.Second) })
	rtsp := startProcess(t, nil, io.Discard, "mediamtx", "/etc/e2e/mediamtx.yml")
	t.Cleanup(func() { rtsp.stop(syscall.SIGKILL, time.Second) })
	waitPort(t, "127.0.0.1:1883")
	waitPort(t, "127.0.0.1:8554")

	cam := &camera{file: filepath.Join(tmp, "scene.png")}
	cam.scene(t, scene{car1: true})
	// 1280x720, 10 pictures/s, keyframe every 2 s.
	pub := startProcess(t, nil, io.Discard, "ffmpeg", "-hide_banner", "-loglevel", "error",
		"-re", "-f", "image2", "-loop", "1", "-framerate", "10", "-i", cam.file,
		"-vf", "scale=1280:720,noise=alls=4:allf=t", "-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency",
		"-g", "20", "-pix_fmt", "yuv420p", "-f", "rtsp", "-rtsp_transport", "tcp", rtspURL)
	t.Cleanup(func() { pub.stop(syscall.SIGKILL, time.Second) })

	sub := subscribe(t)
	log := &logBuffer{}
	app := startApp(t, log, appEnv(data))
	waitPort(t, "127.0.0.1:8080")
	seed(t, data, 25, 0) // 400 marked pictures
	page := trainViaFrontend(t)
	t.Logf("peak memory of the service after training on 400 pictures: %s", peakMemory(app.cmd.Process.Pid))
	m := activateForm.FindStringSubmatch(page)
	if m == nil {
		t.Fatal(page)
	}
	request(t, "POST", m[1], password)
	sub.expect(t, time.Minute, "present,absent,online")

	self0, child0, _ := cpuSeconds(app.cmd.Process.Pid)
	start := time.Now()
	time.Sleep(duration)
	self1, child1, children := cpuSeconds(app.cmd.Process.Pid)
	elapsed := time.Since(start).Seconds()
	t.Logf("CPU over %.0fs, percent of one core: service %.1f%%, ffmpeg %.1f%%, together %.1f%%",
		elapsed, 100*(self1-self0)/elapsed, 100*(child1-child0)/elapsed, 100*(self1-self0+child1-child0)/elapsed)
	t.Logf("peak memory: service %s", peakMemory(app.cmd.Process.Pid))
	for _, p := range children {
		t.Logf("peak memory: ffmpeg %s", peakMemory(p))
	}
}
