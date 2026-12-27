package singleinstance

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

var testMutexSeq atomic.Uint64

func testMutexName() string {
	return fmt.Sprintf(`Local\TPMSmartCardTest-%d-%d`, os.Getpid(), testMutexSeq.Add(1))
}

func TestDefaultMutexNameIsGlobal(t *testing.T) {
	if !strings.HasPrefix(DefaultMutexName, `Global\`) {
		t.Fatalf("默认互斥量应在 Global 命名空间：%q", DefaultMutexName)
	}
	if strings.TrimPrefix(DefaultMutexName, `Global\`) == "" {
		t.Fatalf("默认互斥量名称不能为空：%q", DefaultMutexName)
	}
}

func TestAcquireRejectsSecondInstanceAndReleases(t *testing.T) {
	name := testMutexName()
	if Running(name) {
		t.Fatal("未持有时 Running 应为 false")
	}
	first, already, err := Acquire(name)
	if err != nil || already || first == nil {
		t.Fatalf("首次抢锁失败: lock=%v already=%v err=%v", first, already, err)
	}
	if first.Name() != name {
		t.Fatalf("锁名称不匹配: %q", first.Name())
	}
	if !Running(name) {
		t.Fatal("持锁期间 Running 应为 true")
	}
	second, already, err := Acquire(name)
	if err != nil || !already || second != nil {
		t.Fatalf("重复启动应判定已有实例: lock=%v already=%v err=%v", second, already, err)
	}
	first.Release()
	if Running(name) {
		t.Fatal("释放后 Running 应为 false")
	}
	first.Release() // 重复释放安全
	third, already, err := Acquire(name)
	if err != nil || already || third == nil {
		t.Fatalf("释放后应可重新抢锁: lock=%v already=%v err=%v", third, already, err)
	}
	third.Release()
}

func TestDistinctMutexNamesAreIndependent(t *testing.T) {
	first, already, err := Acquire(testMutexName())
	if err != nil || already || first == nil {
		t.Fatalf("首个名称抢锁失败: %v %v", already, err)
	}
	defer first.Release()
	other, already, err := Acquire(testMutexName())
	if err != nil || already || other == nil {
		t.Fatalf("不同名称不应相互阻塞: %v %v", already, err)
	}
	other.Release()
}

func TestEmptyNameFallsBackToDefault(t *testing.T) {
	ptr, name, err := mutexNamePtr("")
	if err != nil || ptr == nil || name != DefaultMutexName {
		t.Fatalf("空名称应回退到默认互斥量: name=%q err=%v", name, err)
	}
}
