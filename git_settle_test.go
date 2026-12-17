//go:build git

package main

import (
	"testing"
	"time"
)

// After an edit the text is compared again only once it stopped changing
// for gitTextSettle.
func TestGitWaitForSettle(t *testing.T) {
	var st gitFileState
	st.waking = true // no timer: the test has no screen to wake up
	t0 := time.Now()
	if !st.waitForSettle(5, t0) {
		t.Fatal("compared right after an edit")
	}
	if !st.waitForSettle(6, t0.Add(gitTextSettle-time.Millisecond)) {
		t.Fatal("compared while the typing goes on")
	}
	// Version 6 is from t0+settle-1ms: it settles a settle time after that.
	if !st.waitForSettle(6, t0.Add(gitTextSettle)) {
		t.Fatal("compared before version 6 settled")
	}
	if st.waitForSettle(6, t0.Add(2*gitTextSettle)) {
		t.Fatal("not compared once the text settled")
	}
}
