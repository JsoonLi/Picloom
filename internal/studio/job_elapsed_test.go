package studio

import (
	"errors"
	"os"
	"testing"
	"time"

	"image2ai/internal/domain"
	"image2ai/internal/locale"
)

func TestGenerationCardShowsElapsedSeconds(t *testing.T) {
	a, tt, b, _ := fixture(t, 1280, 900)
	b.generateRelease = make(chan struct{})
	defer close(b.generateRelease)
	a.startJob(domain.GenerateArgs{JobID: "elapsed", Prompt: "计时测试", ProviderID: "local", Model: "studio-image", Size: "1024x1024"}, "Local")
	// Use the renderer's controlled clock, not wall-clock sleeps.
	a.jobs[0].startedAt = tt.Now()
	tt.Frame()
	if !tt.HasText("已耗时 0 秒") {
		t.Fatal("a newly submitted generation must display elapsed seconds")
	}
	tt.Advance(time.Second)
	if !tt.HasText("已耗时 1 秒") {
		t.Fatal("elapsed seconds must update without input or progress callbacks")
	}
	tt.Advance(64 * time.Second)
	if !tt.HasText("已耗时 65 秒") {
		t.Fatal("elapsed seconds must continue counting beyond a minute")
	}
	if output := os.Getenv("IMAGE2AI_JOB_SNAPSHOTS"); output != "" {
		writeMarkupSnapshot(t, tt, output, "elapsed-light")
		tt.SetDark(true)
		writeMarkupSnapshot(t, tt, output, "elapsed-dark")
		tt.SetSize(740, 560)
		writeMarkupSnapshot(t, tt, output, "elapsed-compact")
	}
	previous := locale.Current()
	t.Cleanup(func() { locale.Set(previous) })
	locale.Set(locale.English)
	tt.Frame()
	if !tt.HasText("Elapsed: 65 s") {
		t.Fatal("elapsed label must follow the interface language")
	}
}

func TestFailedGenerationCardKeepsFinalElapsedSeconds(t *testing.T) {
	a, tt, _, _ := fixture(t, 1280, 900)
	a.jobs = []*job{{
		Args:      domain.GenerateArgs{JobID: "failed-elapsed", Prompt: "计时测试", Model: "studio-image"},
		Progress:  domain.Progress{Status: "error", Stage: "生成失败", Error: "本机模拟错误"},
		startedAt: tt.Now().Add(-12 * time.Second), finishedAt: tt.Now(),
	}}
	tt.Frame()
	if !tt.HasText("已耗时 12 秒") {
		t.Fatal("failed generation must show its final duration")
	}
	tt.Advance(30 * time.Second)
	tt.Frame()
	if !tt.HasText("已耗时 12 秒") {
		t.Fatal("finished generation must not keep counting")
	}
	if output := os.Getenv("IMAGE2AI_JOB_SNAPSHOTS"); output != "" {
		writeMarkupSnapshot(t, tt, output, "elapsed-failed")
	}
}

func TestGenerationCapturesStartAndFinishTimes(t *testing.T) {
	a, tt, b, _ := fixture(t, 1280, 900)
	b.generateStarted = make(chan domain.GenerateArgs, 1)
	b.generateRelease = make(chan struct{})
	a.startJob(domain.GenerateArgs{JobID: "timing", Prompt: "计时测试", Model: "studio-image"}, "Local")
	select {
	case <-b.generateStarted:
	case <-time.After(time.Second):
		t.Fatal("generation did not start")
	}
	task := a.jobs[0]
	if task.startedAt.IsZero() || !task.finishedAt.IsZero() || !task.running {
		t.Fatal("running generation must have a start time and no finish time")
	}
	b.fail = errors.New("本机模拟错误")
	close(b.generateRelease)
	settle(a, tt)
	if task.finishedAt.IsZero() || task.finishedAt.Before(task.startedAt) || task.running {
		t.Fatal("generation must capture the finish time when its backend returns")
	}
}
