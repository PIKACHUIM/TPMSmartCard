package main

import (
	"fmt"
	"os"
	"sync/atomic"
	"testing"
)

var mainTestMutexSeq atomic.Uint64

func mainTestMutexName() string {
	return fmt.Sprintf(`Local\TPMSmartCardMainTest-%d-%d`, os.Getpid(), mainTestMutexSeq.Add(1))
}

func TestServiceModeSkipsGUILockAndDuplicateGUIRejected(t *testing.T) {
	name := mainTestMutexName()
	serviceOpts := parseLaunchArgs([]string{"--service"})

	// 服务模式不参与 GUI 单实例锁：即使 GUI 锁被占用也不应被挡住。
	lock, already, err := claimGUIInstance(serviceOpts, name)
	if err != nil || already || lock != nil {
		t.Fatalf("--service 不应受 GUI 锁影响: lock=%v already=%v err=%v", lock, already, err)
	}

	held, already, err := claimGUIInstance(launchOptions{}, name)
	if err != nil || already || held == nil {
		t.Fatalf("GUI 首次抢锁失败: lock=%v already=%v err=%v", held, already, err)
	}
	defer held.Release()

	// 服务模式在 GUI 运行期间同样不被阻塞。
	if lock, already, err = claimGUIInstance(serviceOpts, name); err != nil || already || lock != nil {
		t.Fatalf("GUI 运行时 --service 仍不应被 GUI 锁挡住: lock=%v already=%v err=%v", lock, already, err)
	}

	for _, opts := range []launchOptions{
		{},                                 // 手动/重复双击
		{minimized: true},                  // 服务自启/--minimized
		{backup: `C:\temp\backup.tsb`},     // .tsb 关联启动
		{minimized: true, backup: `x.tsb`}, // 组合
	} {
		dup, dupAlready, dupErr := claimGUIInstance(opts, name)
		if dupErr != nil || !dupAlready || dup != nil {
			t.Fatalf("重复 GUI 启动应被拒绝: opts=%+v lock=%v already=%v err=%v", opts, dup, dupAlready, dupErr)
		}
	}

	held.Release()
	next, already, err := claimGUIInstance(launchOptions{}, name)
	if err != nil || already || next == nil {
		t.Fatalf("释放后应可重新启动: lock=%v already=%v err=%v", next, already, err)
	}
	next.Release()
}
